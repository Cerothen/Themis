package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	lib "github.com/nikoksr/notify"
	"github.com/nikoksr/notify/service/amazonses"
	"github.com/nikoksr/notify/service/amazonsns"
	"github.com/nikoksr/notify/service/bark"
	"github.com/nikoksr/notify/service/discord"
	"github.com/nikoksr/notify/service/mail"
	"github.com/nikoksr/notify/service/mailgun"
	"github.com/nikoksr/notify/service/mailtrap"
	"github.com/nikoksr/notify/service/matrix"
	"github.com/nikoksr/notify/service/mattermost"
	"github.com/nikoksr/notify/service/msteams"
	"github.com/nikoksr/notify/service/plivo"
	"github.com/nikoksr/notify/service/pushbullet"
	"github.com/nikoksr/notify/service/pushover"
	"github.com/nikoksr/notify/service/rocketchat"
	"github.com/nikoksr/notify/service/sendgrid"
	"github.com/nikoksr/notify/service/slack"
	"github.com/nikoksr/notify/service/telegram"
	"github.com/nikoksr/notify/service/textmagic"
	"github.com/nikoksr/notify/service/twilio"
	"maunium.net/go/mautrix/id"

	"github.com/Cerothen/themis/server/internal/guard"
)

// Config is a target's service settings, field id to value. Lists are comma
// or newline separated.
type Config map[string]string

func list(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type sender func(ctx context.Context, subject, message string) error

func (s sender) Send(ctx context.Context, subject, message string) error {
	return s(ctx, subject, message)
}

// build returns the sender for one service. client is the guarded HTTP client
// for the services that post to a URL typed by a person.
// typedHost names the fields that hold a server address for services whose
// library uses its own connection instead of the guarded client.
var typedHost = map[string]string{"smtp": "host", "matrix": "homeserver", "mattermost": "url", "rocketchat": "url", "bark": "server_url", "syslog": "address"}

// checkHost refuses private addresses for those services, unless allowed.
func (s *Service) checkHost(ctx context.Context, service string, c Config) error {
	host := c[typedHost[service]]
	if s.AllowPrivate || host == "" {
		return nil
	}
	if u, err := url.Parse(host); err == nil && u.Host != "" {
		host = u.Hostname()
	} else if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if err := guard.CheckHost(ctx, host); err != nil {
		return fmt.Errorf("%w (set security.allowPrivateFetch to use a server on your own network)", err)
	}
	return nil
}

func build(ctx context.Context, service string, c Config, client *http.Client) (lib.Notifier, error) {
	switch service {
	case "smtp":
		s := mail.New(c["from"], c["host"]+":"+c["port"])
		if c["username"] != "" {
			s.AuthenticateSMTP("", c["username"], c["password"], c["host"])
		}
		s.BodyFormat(mail.PlainText)
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "ses":
		s, err := amazonses.New(c["access_key_id"], c["secret_access_key"], c["region"], c["from"])
		if err != nil {
			return nil, err
		}
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "sns":
		s, err := amazonsns.New(c["access_key_id"], c["secret_access_key"], c["region"])
		if err != nil {
			return nil, err
		}
		s.AddReceivers(c["topic_arn"])
		return s, nil
	case "mailgun":
		s := mailgun.New(c["domain"], c["api_key"], c["from"])
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "mailtrap":
		s := mailtrap.New(c["token"], c["from"])
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "sendgrid":
		s := sendgrid.New(c["api_key"], c["from"], "")
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "discord":
		s := discord.New()
		if err := s.AuthenticateWithBotToken(c["bot_token"]); err != nil {
			return nil, err
		}
		s.AddReceivers(list(c["channel_ids"])...)
		return s, nil
	case "slack":
		s := slack.New(c["token"])
		s.AddReceivers(list(c["channel_ids"])...)
		return s, nil
	case "telegram":
		s, err := telegram.New(c["token"])
		if err != nil {
			return nil, err
		}
		for _, v := range list(c["chat_ids"]) {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("chat id %q is not a number", v)
			}
			s.AddReceivers(n)
		}
		s.SetParseMode("")
		return s, nil
	case "matrix":
		return matrix.New(id.UserID(c["user_id"]), id.RoomID(c["room_id"]), c["homeserver"], c["access_token"])
	case "msteams":
		s := msteams.New()
		s.SetHTTPClient(client)
		s.AddReceivers(c["webhook_url"])
		return s, nil
	case "googlechat":
		return sender(func(ctx context.Context, subject, message string) error {
			return postJSON(ctx, client, c["webhook_url"], map[string]string{"text": subject + "\n" + message})
		}), nil
	case "mattermost":
		s := mattermost.New(c["url"])
		if err := s.LoginWithCredentials(ctx, c["username"], c["password"]); err != nil {
			return nil, err
		}
		s.AddReceivers(list(c["channel_ids"])...)
		return s, nil
	case "rocketchat":
		u, err := url.Parse(c["url"])
		if err != nil || u.Host == "" {
			return nil, errors.New("server URL is not a URL")
		}
		s, err := rocketchat.New(u.Host, u.Scheme, c["user_id"], c["token"])
		if err != nil {
			return nil, err
		}
		s.AddReceivers(list(c["channel_ids"])...)
		return s, nil
	case "pushover":
		s := pushover.New(c["token"])
		s.AddReceivers(list(c["recipients"])...)
		return s, nil
	case "pushbullet":
		s := pushbullet.New(c["token"])
		s.AddReceivers(list(c["device_nicknames"])...)
		return s, nil
	case "bark":
		if c["server_url"] != "" {
			return bark.NewWithServers(c["device_key"], c["server_url"]), nil
		}
		return bark.New(c["device_key"]), nil
	case "pagerduty":
		return sender(func(ctx context.Context, subject, message string) error {
			return postJSON(ctx, client, "https://events.pagerduty.com/v2/enqueue", map[string]any{
				"routing_key": c["routing_key"], "event_action": "trigger",
				"payload": map[string]string{"summary": subject + ": " + message, "source": "themis", "severity": "warning"}})
		}), nil
	case "twilio":
		s, err := twilio.New(c["account_sid"], c["auth_token"], c["from"])
		if err != nil {
			return nil, err
		}
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "plivo":
		s, err := plivo.New(&plivo.ClientOptions{AuthID: c["auth_id"], AuthToken: c["auth_token"], HTTPClient: client}, &plivo.MessageOptions{Source: c["from"]})
		if err != nil {
			return nil, err
		}
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "textmagic":
		s := textmagic.New(c["username"], c["api_key"])
		s.AddReceivers(list(c["to"])...)
		return s, nil
	case "http":
		method := c["method"]
		if method == "" {
			method = http.MethodPost
		}
		return sender(func(ctx context.Context, subject, message string) error {
			body, _ := json.Marshal(map[string]string{"title": subject, "subject": subject, "message": message})
			req, err := http.NewRequestWithContext(ctx, method, c["url"], bytes.NewReader(body))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			for _, line := range strings.Split(c["headers"], "\n") {
				if k, v, ok := strings.Cut(line, ":"); ok {
					req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
				}
			}
			return do(client, req)
		}), nil
	case "syslog":
		return syslogSender(c)
	}
	return nil, fmt.Errorf("unknown notification service %q", service)
}

func postJSON(ctx context.Context, client *http.Client, url string, v any) error {
	b, _ := json.Marshal(v)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return do(client, req)
}

func do(client *http.Client, req *http.Request) error {
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode >= 300 {
		return fmt.Errorf("the service answered %d", res.StatusCode)
	}
	return nil
}
