// Package push sends Web Push notifications to guardians' browsers (VAPID, RFC 8292).
package push

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Service is safe for concurrent use.
type Service struct {
	DB         *sql.DB
	PublicKey  string
	privateKey string
	subscriber string
	Client     webpush.HTTPClient // nil means http.DefaultClient
}

// New loads the VAPID key pair from dataDir/vapid.json, creating it on first use. subscriber
// identifies this server to push services (a URL or mailto:).
func New(db *sql.DB, dataDir, subscriber string) (*Service, error) {
	path := filepath.Join(dataDir, "vapid.json")
	var keys struct{ Public, Private string }
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		keys.Private, keys.Public, err = webpush.GenerateVAPIDKeys()
		if err == nil {
			b, _ = json.Marshal(keys)
			err = os.WriteFile(path, b, 0o600)
		}
	} else if err == nil {
		err = json.Unmarshal(b, &keys)
	}
	if err != nil {
		return nil, fmt.Errorf("vapid keys: %w", err)
	}
	if subscriber == "" {
		subscriber = "https://localhost"
	}
	return &Service{DB: db, PublicKey: keys.Public, privateKey: keys.Private, subscriber: subscriber}, nil
}

// Subscription is what a browser's PushManager.subscribe returns.
type Subscription struct {
	Endpoint string `json:"endpoint" format:"uri" maxLength:"2000"`
	Keys     struct {
		P256dh string `json:"p256dh" maxLength:"200"`
		Auth   string `json:"auth" maxLength:"100"`
	} `json:"keys"`
}

// ErrInvalid means the subscription can't be used.
var ErrInvalid = errors.New("push endpoint must be an https URL")

func (s *Service) Subscribe(ctx context.Context, userID string, sub Subscription) error {
	if !strings.HasPrefix(sub.Endpoint, "https://") || sub.Keys.P256dh == "" || sub.Keys.Auth == "" {
		return ErrInvalid
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO push_subscription (endpoint, user_id, p256dh, auth) VALUES (?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = excluded.user_id, p256dh = excluded.p256dh, auth = excluded.auth`,
		sub.Endpoint, userID, sub.Keys.P256dh, sub.Keys.Auth)
	return err
}

func (s *Service) Unsubscribe(ctx context.Context, userID, endpoint string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM push_subscription WHERE endpoint = ? AND user_id = ?`, endpoint, userID)
	return err
}

// Message is the JSON the service worker receives.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
	// Urgent asks the browser to vibrate hard and alert again (emergency calls).
	Urgent bool `json:"urgent,omitempty"`
}

// Send notifies the browsers of the given users. Gone subscriptions are removed.
func (s *Service) Send(ctx context.Context, userIDs []string, msg Message) {
	body, _ := json.Marshal(msg)
	for _, uid := range userIDs {
		rows, err := s.DB.QueryContext(ctx, `SELECT endpoint, p256dh, auth FROM push_subscription WHERE user_id = ?`, uid)
		if err != nil {
			slog.Warn("push: list subscriptions", "err", err)
			return
		}
		var subs []webpush.Subscription
		for rows.Next() {
			var w webpush.Subscription
			if rows.Scan(&w.Endpoint, &w.Keys.P256dh, &w.Keys.Auth) == nil {
				subs = append(subs, w)
			}
		}
		rows.Close()
		for i := range subs {
			status, err := s.SendRaw(ctx, subs[i].Endpoint, subs[i].Keys.P256dh, subs[i].Keys.Auth, body, 1800)
			switch {
			case err != nil:
				slog.Warn("push: send", "err", err)
			case status == http.StatusNotFound || status == http.StatusGone:
				_, _ = s.DB.ExecContext(ctx, `DELETE FROM push_subscription WHERE endpoint = ?`, subs[i].Endpoint)
			case status >= 300:
				slog.Warn("push: rejected", "status", status)
			}
		}
	}
}

// SendRaw sends one encrypted Web Push message (RFC 8291) signed with this server's VAPID key and
// returns the push service's status code. UnifiedPush endpoints use this too.
func (s *Service) SendRaw(ctx context.Context, endpoint, p256dh, auth string, body []byte, ttl int) (int, error) {
	sub := &webpush.Subscription{Endpoint: endpoint}
	sub.Keys.P256dh, sub.Keys.Auth = p256dh, auth
	res, err := webpush.SendNotificationWithContext(ctx, body, sub, &webpush.Options{
		HTTPClient: s.Client, Subscriber: s.subscriber, TTL: ttl, Urgency: webpush.UrgencyHigh,
		VAPIDPublicKey: s.PublicKey, VAPIDPrivateKey: s.privateKey,
	})
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}
