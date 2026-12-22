package notify

import (
	"strconv"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/policyspec"
)

// Args are the values of a text, by name.
type Args map[string]any

// Word is an entry of `words` in shared/notify/texts.yaml.
type Word string

// Count is a number of minutes, hours or days.
type Count struct {
	N    int
	Unit string
}

// Span is a length of time in hours and minutes.
type Span time.Duration

// NameOr is a name someone typed, or a word when there is none.
func NameOr(name string, w Word) any {
	if name == "" {
		return w
	}
	return name
}

// Rendered is a message in one language, ready to send.
type Rendered struct {
	Title, Body, URL, Tag, Lang string
	Urgent                      bool
	Actions                     []Button
}

// Button is an Action in one language, as the service worker gets it (web/public/push-sw.js).
type Button struct {
	Title string         `json:"title"`
	Path  string         `json:"path,omitempty"`
	Body  map[string]any `json:"body,omitempty"`
	Done  string         `json:"done,omitempty"`
	URL   string         `json:"url,omitempty"`
}

const fallbackLanguage = "en"

func pick[T any](m map[string]T, lang string) T {
	if v, ok := m[lang]; ok {
		return v
	}
	return m[fallbackLanguage]
}

// Render writes the message in a language, English when it isn't one of ours.
func (s *Service) Render(m Message, lang string) Rendered {
	t := &s.Spec.NotifyTexts
	id := m.Text
	if id == "" {
		id = m.Event
	}
	langs := t.Texts[id]
	if _, ok := langs[lang]; !ok {
		lang = fallbackLanguage
	}
	text := langs[lang]
	if text.Title == "" {
		text.Title = id
	}
	var pairs []string
	for k, v := range m.Args {
		pairs = append(pairs, "{"+k+"}", value(t, v, lang))
	}
	r := strings.NewReplacer(pairs...)
	var buttons []Button
	for _, a := range m.Actions {
		b := Button{Title: value(t, a.Word, lang), Path: a.Path, Body: a.Body, URL: a.URL}
		if a.Done != "" {
			b.Done = value(t, a.Done, lang)
		}
		buttons = append(buttons, b)
	}
	tag := m.Event
	if len(buttons) > 0 {
		tag = m.URL // each request keeps a notification of its own
	}
	return Rendered{Actions: buttons, Title: strings.TrimSpace(r.Replace(text.Title)), Body: strings.TrimSpace(r.Replace(text.Body)),
		URL: m.URL, Tag: tag, Lang: lang, Urgent: m.Urgency == "high"}
}

func value(t *policyspec.NotifyTexts, v any, lang string) string {
	switch v := v.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case Word:
		if w := pick(t.Words[string(v)], lang); w != "" {
			return w
		}
		return string(v)
	case Count:
		p := pick(t.Counts[v.Unit], lang)
		form := p.Other
		// French counts zero as singular; the other languages do not.
		if v.N == 1 || v.N == 0 && lang == "fr" {
			form = p.One
		}
		return strings.ReplaceAll(form, "{n}", strconv.Itoa(v.N))
	case Span:
		total := int(time.Duration(v) / time.Minute)
		h, m := Count{total / 60, "hours"}, Count{total % 60, "minutes"}
		switch {
		case h.N == 0:
			return value(t, m, lang)
		case m.N == 0:
			return value(t, h, lang)
		}
		return value(t, h, lang) + " " + value(t, m, lang)
	}
	return ""
}
