// Package wake wakes sleeping tablets between check-ins with UnifiedPush (Web Push) or FCM.
// The message carries no data beyond {"wake":1}; the tablet then checks in as usual.
package wake

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/push"
)

// Kinds of wake target.
const (
	FCM         = "fcm"
	UnifiedPush = "unifiedpush"
)

// MinGap is the shortest time between two wake-ups of one tablet. RulesDelay collects changes
// while a parent is still editing. TTL is how long the push service keeps a wake-up for a tablet
// that is out of reach; a sleeping one may not check in by itself for nearly three hours.
const (
	MinGap     = 30 * time.Second
	RulesDelay = time.Minute
	TTL        = 3 * time.Hour
	// Unreliable is how many wake-ups in a row a device must miss until it is told to check in as
	// often as one that no push can wake.
	Unreliable = 2
)

// answerTime is how long a woken device has to get in touch. After that the wake-up is sent once
// more, and after as long again it counts as missed. Tests shorten it.
var answerTime = 75 * time.Second

// Target is what a tablet registers.
type Target struct {
	Kind   string `json:"kind" enum:"fcm,unifiedpush"`
	Target string `json:"target" minLength:"1" maxLength:"4096" doc:"FCM registration token, or the UnifiedPush endpoint URL"`
	P256dh string `json:"p256dh,omitempty" required:"false" maxLength:"200" doc:"UnifiedPush only: the Web Push public key"`
	Auth   string `json:"auth,omitempty" required:"false" maxLength:"100" doc:"UnifiedPush only: the Web Push auth secret"`
}

// Offer tells a tablet which wake methods this server can use.
type Offer struct {
	UnifiedPushVapid string    `json:"unifiedPushVapid,omitempty" doc:"Server VAPID public key; set when UnifiedPush is accepted"`
	FCM              *FCMOffer `json:"fcm,omitempty" doc:"Firebase app values for initialising FCM at runtime; set when FCM is configured"`
	Registered       string    `json:"registered,omitempty" enum:"fcm,unifiedpush" doc:"The kind of wake target the server holds for this tablet, if any"`
	Unreliable       bool      `json:"unreliable,omitempty" doc:"The last wake-ups got no answer: check in as if there were no push, and register again"`
}

// FCMOffer holds the public Firebase app values a tablet needs (no secrets).
type FCMOffer struct {
	ProjectID string `json:"projectId"`
	AppID     string `json:"appId"`
	APIKey    string `json:"apiKey"`
	SenderID  string `json:"senderId"`
}

// ErrInvalid is returned for a target this server won't use.
var ErrInvalid = errors.New("wake target not accepted by this server")

// Service is safe for concurrent use. A nil *Service does nothing.
type Service struct {
	DB   *sql.DB
	Push *push.Service

	unifiedPush bool
	fcm         *config.FCM
	fcmClient   *http.Client
	// Endpoint overrides the FCM send URL (tests).
	Endpoint string

	// Online, if set, reports tablets with a live connection; they need no wake-up.
	Online func(deviceID string) bool
	// Result, if set, hears when a wake-up was answered or missed.
	Result func(deviceID string)

	mu   sync.Mutex
	next map[string]*planned
	last map[string]time.Time
	open map[string]string // when the wake-up that waits for an answer was first sent
}

type planned struct {
	at    time.Time
	timer *time.Timer
}

// New returns a service. FCM credentials are read once here.
func New(ctx context.Context, db *sql.DB, p *push.Service, cfg config.Wake) (*Service, error) {
	s := &Service{DB: db, Push: p, unifiedPush: cfg.UnifiedPush && p != nil, last: map[string]time.Time{}, next: map[string]*planned{}, open: map[string]string{}}
	if cfg.FCM.Enabled() {
		b, err := os.ReadFile(cfg.FCM.CredentialsFile)
		if err != nil {
			return nil, fmt.Errorf("wake.fcm.credentialsFile: %w", err)
		}
		creds, err := google.CredentialsFromJSON(ctx, b, "https://www.googleapis.com/auth/firebase.messaging")
		if err != nil {
			return nil, fmt.Errorf("wake.fcm.credentialsFile: %w", err)
		}
		f := cfg.FCM
		s.fcm = &f
		s.fcmClient = oauth2.NewClient(context.WithoutCancel(ctx), creds.TokenSource)
		s.fcmClient.Timeout = 15 * time.Second
		s.Endpoint = "https://fcm.googleapis.com/v1/projects/" + f.ProjectID + "/messages:send"
	}
	return s, nil
}

// Offer is what to tell a tablet at check-in.
func (s *Service) Offer(ctx context.Context, deviceID string) *Offer {
	if s == nil || (!s.unifiedPush && s.fcm == nil) {
		return nil
	}
	o := &Offer{}
	var missed int
	var failure string
	_ = s.DB.QueryRowContext(ctx, `SELECT kind, missed, last_error FROM device_wake WHERE device_id = ?`, deviceID).Scan(&o.Registered, &missed, &failure)
	o.Unreliable = missed >= Unreliable || failure == errDisconnected.Error()
	if s.unifiedPush {
		o.UnifiedPushVapid = s.Push.PublicKey
	}
	if s.fcm != nil {
		o.FCM = &FCMOffer{ProjectID: s.fcm.ProjectID, AppID: s.fcm.AppID, APIKey: s.fcm.APIKey, SenderID: s.fcm.SenderID}
	}
	return o
}

// Register stores a tablet's wake target, replacing any earlier one.
func (s *Service) Register(ctx context.Context, deviceID string, t Target) error {
	switch {
	case s == nil:
		return ErrInvalid
	case t.Kind == UnifiedPush && s.unifiedPush && strings.HasPrefix(t.Target, "https://") && t.P256dh != "" && t.Auth != "":
	case t.Kind == FCM && s.fcm != nil && !strings.ContainsAny(t.Target, " /\n"):
		t.P256dh, t.Auth = "", ""
	default:
		return ErrInvalid
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO device_wake (device_id, kind, target, p256dh, auth, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET kind = excluded.kind, target = excluded.target, p256dh = excluded.p256dh, auth = excluded.auth,
		updated_at = excluded.updated_at, last_error = ''`,
		deviceID, t.Kind, t.Target, t.P256dh, t.Auth, now())
	return err
}

// Forget removes a tablet's wake target.
func (s *Service) Forget(ctx context.Context, deviceID string) error {
	if s == nil {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM device_wake WHERE device_id = ?`, deviceID)
	return err
}

// Wake asks a tablet to check in now, in the background.
func (s *Service) Wake(deviceID string) { s.plan(deviceID, 0) }

// RulesChanged wakes every sleeping tablet once the changes pause for a moment.
func (s *Service) RulesChanged(ctx context.Context) {
	if s == nil {
		return
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT device_id FROM device_wake`)
	if err != nil {
		slog.Warn("wake", "err", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			s.plan(id, RulesDelay)
		}
	}
}

// plan sends a wake-up after delay, but not within MinGap of the last one. None is lost: one that
// comes too soon is sent later, and several that wait become one.
func (s *Service) plan(deviceID string, delay time.Duration) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	at := time.Now().Add(delay)
	if t := s.last[deviceID].Add(MinGap); at.Before(t) {
		at = t
	}
	if p := s.next[deviceID]; p != nil {
		if !at.Before(p.at) {
			return
		}
		p.timer.Stop()
	}
	p := &planned{at: at}
	p.timer = time.AfterFunc(time.Until(at), func() { s.send(deviceID, p) })
	s.next[deviceID] = p
}

func (s *Service) send(deviceID string, p *planned) {
	s.mu.Lock()
	if s.next[deviceID] != p { // replaced by an earlier one
		s.mu.Unlock()
		return
	}
	delete(s.next, deviceID)
	if s.Online != nil && s.Online(deviceID) {
		s.mu.Unlock()
		return
	}
	s.last[deviceID] = time.Now()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.WakeNow(ctx, deviceID); err != nil && !errors.Is(err, ErrNoTarget) {
		slog.Warn("wake", "device", deviceID, "err", err)
	}
}

// errDisconnected is ntfy's answer 507: no push app has listened on this address for a day, so
// nothing sent to it can arrive.
var errDisconnected = errors.New("push service answered 507: the push app on the device is not connected")

// ErrNoTarget means the tablet has not registered a usable wake target.
var ErrNoTarget = errors.New("tablet has no wake target")

// WakeNow sends one wake message and waits for the push service's answer. Whether the device
// answers is looked at in the background.
func (s *Service) WakeNow(ctx context.Context, deviceID string) error {
	sent := now()
	err := s.push(ctx, deviceID)
	if errors.Is(err, ErrNoTarget) {
		return err
	}
	s.mu.Lock()
	_, waiting := s.open[deviceID]
	if !waiting {
		s.open[deviceID] = sent
	}
	s.mu.Unlock()
	if !waiting {
		_, _ = s.DB.ExecContext(ctx, `UPDATE device_wake SET sent_at = ?, answered = NULL WHERE device_id = ?`, sent, deviceID)
		time.AfterFunc(answerTime, func() { s.look(deviceID, sent, false) })
	}
	return err
}

// look sees whether a device got in touch since it was woken. If not, it is woken once
// more, and then the wake-up counts as missed.
func (s *Service) look(deviceID, sent string, again bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var answered bool
	err := s.DB.QueryRowContext(ctx, `SELECT coalesce(last_seen_at, '') >= ? FROM device WHERE id = ?`, sent, deviceID).Scan(&answered)
	if err == nil && !answered && !again {
		slog.Info("wake: no answer, sent again", "device", deviceID)
		if s.push(ctx, deviceID) != ErrNoTarget {
			time.AfterFunc(answerTime, func() { s.look(deviceID, sent, true) })
			return
		}
	}
	s.mu.Lock()
	delete(s.open, deviceID)
	s.mu.Unlock()
	if err != nil {
		return // the device is gone
	}
	if !answered {
		slog.Warn("wake: the device did not answer", "device", deviceID)
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE device_wake SET answered = ?1, missed = CASE WHEN ?1 THEN 0 ELSE missed + 1 END WHERE device_id = ?2`, answered, deviceID)
	if s.Result != nil {
		s.Result(deviceID)
	}
}

func (s *Service) push(ctx context.Context, deviceID string) error {
	var kind, target, p256dh, auth string
	err := s.DB.QueryRowContext(ctx, `SELECT kind, target, p256dh, auth FROM device_wake WHERE device_id = ?`, deviceID).Scan(&kind, &target, &p256dh, &auth)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoTarget
	}
	if err != nil {
		return err
	}
	var status int
	switch {
	case kind == UnifiedPush && s.unifiedPush:
		status, err = s.Push.SendRaw(ctx, nil, target, p256dh, auth, []byte(`{"wake":1}`), int(TTL.Seconds()))
	case kind == FCM && s.fcm != nil:
		status, err = s.sendFCM(ctx, target)
	default:
		return ErrNoTarget
	}
	if err == nil && kind == UnifiedPush && status == http.StatusInsufficientStorage {
		err = errDisconnected
	} else if err == nil && status >= 300 {
		err = fmt.Errorf("push service answered %d", status)
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		_ = s.Forget(ctx, deviceID) // the token or endpoint no longer exists
		return err
	}
	if err != nil {
		_, _ = s.DB.ExecContext(ctx, `UPDATE device_wake SET last_error = ? WHERE device_id = ?`, err.Error(), deviceID)
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE device_wake SET last_ok_at = ?, last_error = '' WHERE device_id = ?`, now(), deviceID)
	return err
}

func (s *Service) sendFCM(ctx context.Context, token string) (int, error) {
	msg := map[string]any{"message": map[string]any{
		"token":   token,
		"data":    map[string]string{"wake": "1"},
		"android": map[string]any{"priority": "HIGH", "ttl": fmt.Sprintf("%ds", int(TTL.Seconds())), "collapse_key": "wake"},
	}}
	b, _ := json.Marshal(msg)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.fcmClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	// FCM answers 404 UNREGISTERED, or 400 for a malformed token, when a token is gone.
	if res.StatusCode == http.StatusBadRequest && bytes.Contains(body, []byte("registration token is not a valid")) {
		return http.StatusNotFound, nil
	}
	return res.StatusCode, nil
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
