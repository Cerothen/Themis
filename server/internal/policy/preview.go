package policy

import (
	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// Tests are optional things to check against the resolved policy.
type Tests struct {
	App, Domain, Number, SSID string
}

// PreviewResult answers "what would happen?" for a child, device and time
// (Reports > Policy and the editors' Preview).
type PreviewResult struct {
	Effective  Effective        `json:"effective"`
	Window     *Segment         `json:"window,omitempty"` // the segment covering Input.Now
	Tests      map[string]Match `json:"tests,omitempty"`
	NotApplied []NotApplied     `json:"notApplied"`
}

// Preview resolves in and runs the tests.
func Preview(spec policyspec.Spec, m capabilities.Matrix, in Input, caps DeviceCaps, t Tests) (PreviewResult, error) {
	e, err := Resolve(spec, in)
	if err != nil {
		return PreviewResult{}, err
	}
	r := PreviewResult{Effective: e, NotApplied: nz(NotAppliedFor(e, spec, m, caps)), Tests: map[string]Match{}}
	if s, ok := e.At(in.Now); ok {
		r.Window = &s
	}
	if t.App != "" {
		r.Tests["app"] = e.MatchApp(t.App)
	}
	if t.Domain != "" {
		r.Tests["domain"] = e.MatchDomain(t.Domain)
	}
	if t.Number != "" {
		r.Tests["number"] = e.MatchNumber(t.Number)
	}
	if t.SSID != "" {
		r.Tests["wifi"] = e.MatchWifi(t.SSID)
	}
	return r, nil
}
