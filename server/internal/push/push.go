// Package push sends Web Push messages (VAPID, RFC 8292): to parents' browsers for
// notifications, and to UnifiedPush distributors to wake devices.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Service is safe for concurrent use.
type Service struct {
	PublicKey  string
	privateKey string
	subscriber string
	Client     webpush.HTTPClient // nil means http.DefaultClient
}

// New loads the VAPID key pair from dataDir/vapid.json, creating it on first use. subscriber
// identifies this server to push services (a URL or mailto:).
func New(dataDir, subscriber string) (*Service, error) {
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
	return &Service{PublicKey: keys.Public, privateKey: keys.Private, subscriber: subscriber}, nil
}

// SendRaw sends one encrypted Web Push message (RFC 8291) signed with this server's VAPID key and
// returns the push service's status code. client may be nil.
func (s *Service) SendRaw(ctx context.Context, client webpush.HTTPClient, endpoint, p256dh, auth string, body []byte, ttl int) (int, error) {
	sub := &webpush.Subscription{Endpoint: endpoint}
	sub.Keys.P256dh, sub.Keys.Auth = p256dh, auth
	if client == nil {
		client = s.Client
	}
	res, err := webpush.SendNotificationWithContext(ctx, body, sub, &webpush.Options{
		HTTPClient: client, Subscriber: s.subscriber, TTL: ttl, Urgency: webpush.UrgencyHigh,
		VAPIDPublicKey: s.PublicKey, VAPIDPrivateKey: s.privateKey,
	})
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}
