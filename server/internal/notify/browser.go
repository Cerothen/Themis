package notify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Cerothen/themis/server/internal/guard"
)

// Browser is the service id of a parent's own browser (Web Push).
const Browser = "browser"

// Errors the web app shows in the reader's language (n.err.*).
var (
	ErrBrowserGone     = errors.New("browser_gone")
	ErrBrowserEndpoint = errors.New("browser_endpoint")
	errNoPush          = errors.New("browser push is not available on this server")
)

// pushMessage is the JSON the service worker receives (web/public/push-sw.js).
type pushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
	Lang  string `json:"lang,omitempty"`
	// Urgent asks the browser to vibrate hard and alert again (emergency calls).
	Urgent  bool     `json:"urgent,omitempty"`
	Actions []Button `json:"actions,omitempty"`
}

func (s *Service) browser(ctx context.Context, c Config, m Rendered) error {
	if s.Push == nil {
		return errNoPush
	}
	if !strings.HasPrefix(c["endpoint"], "https://") {
		return ErrBrowserEndpoint
	}
	body, err := json.Marshal(pushMessage{Title: m.Title, Body: m.Body, URL: m.URL, Tag: m.Tag, Lang: m.Lang, Urgent: m.Urgent, Actions: m.Actions})
	if err != nil {
		return err
	}
	status, err := s.Push.SendRaw(ctx, s.Client, c["endpoint"], c["p256dh"], c["auth"], body, 1800)
	switch {
	case errors.Is(err, guard.ErrBlocked):
		return err
	case err != nil:
		return errors.New(scrub(err.Error(), c))
	case status == http.StatusNotFound || status == http.StatusGone:
		return ErrBrowserGone
	case status >= 300:
		return errors.New("the push service answered " + strconv.Itoa(status))
	}
	return nil
}
