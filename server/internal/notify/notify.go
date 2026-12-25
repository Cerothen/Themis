// Package notify delivers events to the notification targets parents set up
// (nikoksr/notify services, and browsers over Web Push). Target settings are
// sealed at rest; events, quiet hours, a minimum urgency and the language
// apply per target.
package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	lib "github.com/nikoksr/notify"

	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/policyspec"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/seal"
)

// Urgency levels, lowest first.
var urgencies = map[string]int{"low": 0, "normal": 1, "high": 2}

// Message is one event to tell people about.
type Message struct {
	Event   string // id from the services registry
	ChildID string // limits delivery to people who see this child
	// DeviceID limits delivery to administrators and people who see a child on
	// this device. Not used when ChildID is set.
	DeviceID string
	Admins   bool // only for administrators
	// Text is the id in shared/notify/texts.yaml, the event's own id when empty.
	Text string
	// Args fills the text in: a string as it is, or a Word, Count or Span of
	// the server's own, which each reader gets in their language.
	Args    Args
	URL     string // path in the web app of what it is about
	Actions []Action
	Urgency string // low, normal (default) or high
}

// Action is a button on a browser's notification: a request made for the reader with their
// sign-in, or a page to open when Path is empty.
type Action struct {
	Word Word // the button's text
	Path string
	Body map[string]any
	Done Word // said when the request went through
	URL  string
}

// Answer are the buttons that approve or refuse a request.
func Answer(path string) []Action {
	return []Action{
		{Word: "approve", Path: path, Body: map[string]any{"approve": true}, Done: "approved"},
		{Word: "refuse", Path: path, Body: map[string]any{"approve": false}, Done: "refused"},
	}
}

// Service sends messages.
type Service struct {
	DB     *sql.DB
	Spec   policyspec.Spec
	Sealer *seal.Sealer
	Push   *push.Service
	Client *http.Client // guarded client for typed URLs
	// AllowPrivate lets services with their own client reach private addresses (security.allowPrivateFetch).
	AllowPrivate bool
	Now          func() time.Time
	// Origin is the address of the web app as people reach it, or "": then messages carry no link.
	Origin func(ctx context.Context) string

	wg sync.WaitGroup
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Seal and Open protect a target's configuration.
func (s *Service) Seal(c Config) []byte {
	b, _ := json.Marshal(c)
	return s.Sealer.Seal(b)
}

// Open unseals a target's configuration.
func (s *Service) Open(sealed []byte) (Config, error) {
	b, err := s.Sealer.Open(sealed)
	if err != nil {
		return nil, err
	}
	var c Config
	return c, json.Unmarshal(b, &c)
}

// Validate checks a configuration against the service's registry fields.
func (s *Service) Validate(service string, c Config) error {
	i := slices.IndexFunc(s.Spec.Services, func(v policyspec.Service) bool { return v.ID == service })
	if i < 0 {
		return fmt.Errorf("unknown service %q", service)
	}
	known := map[string]bool{}
	for _, f := range s.Spec.Services[i].Fields {
		known[f.ID] = true
		if !f.Optional && strings.TrimSpace(c[f.ID]) == "" {
			return fmt.Errorf("%s is required", f.Name)
		}
	}
	for k := range c {
		if !known[k] {
			return fmt.Errorf("unknown field %q", k)
		}
	}
	return nil
}

// Deliver sends to one service now and returns its error without secrets.
func (s *Service) Deliver(ctx context.Context, service string, c Config, m Rendered) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if service == Browser {
		return s.browser(ctx, c, m)
	}
	var n lib.Notifier
	err := s.checkHost(ctx, service, c)
	if err == nil {
		n, err = build(ctx, service, c, s.Client)
	}
	if err == nil {
		notifier := lib.NewWithOptions()
		notifier.UseServices(n)
		body := m.Body
		if m.URL != "" && s.Origin != nil {
			if at := s.Origin(ctx); at != "" {
				body = strings.TrimSpace(body + "\n" + at + m.URL)
			}
		}
		err = notifier.Send(ctx, m.Title, body)
	}
	if err != nil {
		return errors.New(scrub(err.Error(), c))
	}
	return nil
}

// scrub removes every configured value from an error message, so a service
// echoing a token does not put it in the database or the log.
func scrub(msg string, c Config) string {
	for _, v := range c {
		if len(v) >= 6 {
			msg = strings.ReplaceAll(msg, v, "***")
		}
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return msg
}

// Notify sends a message to every subscribed target in its owner's language. It returns
// at once; delivery happens in the background.
func (s *Service) Notify(m Message) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		s.send(ctx, m)
	}()
}

// Wait blocks until background deliveries finish (shutdown and tests).
func (s *Service) Wait() { s.wg.Wait() }

type target struct {
	id, service, owner, events, quietStart, quietEnd, minUrgency, tz, lang string
	sealed                                                                 []byte
}

func (s *Service) always(event string) bool {
	if event == "call.emergency" {
		return true
	}
	return slices.ContainsFunc(s.Spec.Events, func(e policyspec.Event) bool { return e.ID == event && e.Always })
}

// audience is the SQL condition for "the user in column u.id may hear about
// this message": administrators, and people with a group that is linked to
// the child or the device. A message about neither goes to everyone.
func (m Message) audience() (string, []any) {
	switch {
	case m.Admins:
		return "u.is_admin = 1", nil
	case m.ChildID != "":
		return `(u.is_admin = 1 OR EXISTS (SELECT 1 FROM user_group ug JOIN group_child g ON g.group_id = ug.group_id WHERE ug.user_id = u.id AND g.child_id = ?))`, []any{m.ChildID}
	case m.DeviceID != "":
		return `(u.is_admin = 1 OR EXISTS (SELECT 1 FROM user_group ug JOIN group_device g ON g.group_id = ug.group_id WHERE ug.user_id = u.id
			AND g.device_id = (SELECT coalesce(parent_id, id) FROM device WHERE id = ?)))`, []any{m.DeviceID}
	}
	return "1 = 1", nil
}

func (s *Service) send(ctx context.Context, m Message) {
	if m.Urgency == "" {
		m.Urgency = "normal"
	}
	// All at once, so nothing waits for a slow service.
	var wg sync.WaitGroup
	defer wg.Wait()
	always := s.always(m.Event)
	who, args := m.audience()
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.service, coalesce(t.owner_user_id, ''), t.events_json, t.quiet_start, t.quiet_end, t.min_urgency,
		coalesce(u.timezone, ''), coalesce(nullif(t.language, ''), u.language, ''), t.config_sealed
		FROM notify_target t LEFT JOIN user u ON u.id = t.owner_user_id
		WHERE t.enabled = 1 AND (t.owner_user_id IS NULL OR (u.disabled = 0 AND `+who+`))`, args...)
	if err != nil {
		slog.Warn("notify: list targets", "err", err)
		return
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.service, &t.owner, &t.events, &t.quietStart, &t.quietEnd, &t.minUrgency, &t.tz, &t.lang, &t.sealed); err != nil {
			slog.Warn("notify: read target", "err", err)
			continue
		}
		targets = append(targets, t)
	}
	rows.Close()
	for _, t := range targets {
		var events []string
		_ = json.Unmarshal([]byte(t.events), &events)
		if !slices.Contains(events, m.Event) {
			continue
		}
		if !always && (urgencies[m.Urgency] < urgencies[t.minUrgency] || Quiet(s.now(), t.tz, t.quietStart, t.quietEnd)) {
			continue
		}
		wg.Go(func() {
			c, err := s.Open(t.sealed)
			if err == nil {
				err = s.Deliver(ctx, t.service, c, s.Render(m, t.lang))
			}
			s.Record(ctx, t.id, err)
		})
	}
}

// Record stores the outcome of a delivery on the target.
func (s *Service) Record(ctx context.Context, targetID string, err error) {
	now := entity.Timestamp(s.now())
	if err != nil {
		slog.Warn("notify: delivery failed", "target", targetID, "err", err)
		_, _ = s.DB.ExecContext(ctx, `UPDATE notify_target SET last_error = ? WHERE id = ?`, err.Error(), targetID)
		return
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE notify_target SET last_ok_at = ?, last_error = '' WHERE id = ?`, now, targetID)
}

// Quiet reports whether now falls in the quiet hours [start, end) in tz.
// Empty or equal times mean no quiet hours; start after end wraps midnight.
func Quiet(now time.Time, tz, start, end string) bool {
	if start == "" || end == "" || start == end {
		return false
	}
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			now = now.In(loc)
		}
	}
	t := now.Format("15:04")
	if start < end {
		return t >= start && t < end
	}
	return t >= start || t < end
}
