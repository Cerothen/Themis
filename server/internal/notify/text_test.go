package notify

import (
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/policyspec"
)

var placeholder = regexp.MustCompile(`\{\w+\}`)

func values(s string) []string {
	v := placeholder.FindAllString(s, -1)
	slices.Sort(v)
	return slices.Compact(v)
}

// Every text exists in every language, says the same things and is filled in.
func TestTexts(t *testing.T) {
	sp, err := policyspec.Load()
	if err != nil {
		t.Fatal(err)
	}
	n := sp.NotifyTexts
	if len(n.Languages) != 4 {
		t.Fatalf("languages: %v", n.Languages)
	}
	for _, e := range sp.Events {
		if _, ok := n.Texts[e.ID]; !ok {
			t.Errorf("event %s has no text", e.ID)
		}
	}
	for id, langs := range n.Texts {
		en := langs["en"]
		for _, l := range n.Languages {
			x := langs[l]
			if x.Title == "" || x.Body == "" {
				t.Errorf("%s: nothing in %s", id, l)
			}
			// Some languages say the child's name in the title only, for grammar.
			for _, v := range values(x.Title + x.Body) {
				if !slices.Contains(values(en.Title+en.Body), v) {
					t.Errorf("%s/%s: unknown value %s", id, l, v)
				}
			}
			for _, v := range values(en.Title + en.Body) {
				if !slices.Contains(values(x.Title+x.Body), v) {
					t.Errorf("%s/%s: %s is missing", id, l, v)
				}
			}
		}
	}
	for id, langs := range n.Words {
		for _, l := range n.Languages {
			if langs[l] == "" {
				t.Errorf("word %s: nothing in %s", id, l)
			}
		}
	}
	for id, langs := range n.Counts {
		for _, l := range n.Languages {
			if p := langs[l]; !slices.Equal(values(p.One), []string{"{n}"}) || !slices.Equal(values(p.Other), []string{"{n}"}) {
				t.Errorf("count %s/%s: %+v", id, l, p)
			}
		}
	}
}

func TestRender(t *testing.T) {
	sp, err := policyspec.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Spec: sp}
	for _, c := range []struct {
		m           Message
		lang        string
		title, body string
	}{
		{Message{Event: "time.requested", Args: Args{"child": "Sam", "time": Count{15, "minutes"}, "reason": "Please {child}"}}, "en", "Sam asks for more time", "15 minutes. Please {child}"},
		{Message{Event: "time.requested", Args: Args{"child": "Sam", "time": Count{1, "minutes"}, "reason": ""}}, "de", "Sam bittet um mehr Zeit", "1 Minute."},
		{Message{Event: "call.emergency", Args: Args{"child": NameOr("", "someone"), "number": "911"}}, "fr", "Quelqu'un a passé un appel d'urgence", "Numéro 911."},
		{Message{Event: "device.tier_drop", Args: Args{"device": "Tab", "from": Word("tier.device_owner"), "to": Word("tier.notify")}}, "it", "Tab: livello di controllo ridotto", "Da «Proprietario del dispositivo» a «Solo notifiche»."},
		{Message{Event: "earning.revoked", Args: Args{"child": "Sam", "questions": Count{N: 10, Unit: "questions"}, "time": Span(0)}}, "en", "Sam clicked through learning games", "10 questions answered very fast and mostly wrong. Time taken back: 0 minutes. Earning is off until this schedule window ends."},
		{Message{Event: "summary.weekly", Text: "summary.weekly_earned", Args: Args{"child": "Sam", "used": Span(125 * time.Minute), "earned": Span(time.Hour)}}, "de", "Diese Woche: Sam", "Bildschirmzeit: 2 Stunden 5 Minuten\nDurch Lernen verdient: 1 Stunde"},
		{Message{Event: "summary.weekly", Args: Args{"child": "Sam", "used": Span(0)}}, "fr", "Cette semaine : Sam", "Temps d'écran : 0 minute"},
		{Message{Event: "test"}, "xx", "Test notification", "If you can read this, the target works."},
	} {
		if r := s.Render(c.m, c.lang); r.Title != c.title || r.Body != c.body {
			t.Errorf("%s in %s: %q / %q", c.m.Event, c.lang, r.Title, r.Body)
		}
	}
	if r := s.Render(Message{Event: "call.emergency", Urgency: "high", URL: "/x"}, ""); !r.Urgent || r.Lang != "en" || r.URL != "/x" || r.Tag != "call.emergency" {
		t.Errorf("rendered: %+v", r)
	}
}
