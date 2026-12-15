package capabilities

import (
	"bytes"
	"os"
	"testing"
)

func TestCopyIsCurrent(t *testing.T) {
	src, err := os.ReadFile("../../../shared/capabilities/capabilities.yaml")
	if err != nil {
		t.Skip("shared source not present:", err)
	}
	if !bytes.Equal(src, raw) {
		t.Fatal("internal/capabilities/capabilities.yaml is stale: run go generate ./...")
	}
}

func TestParsed(t *testing.T) {
	m := Get()
	if len(m.Features) == 0 || len(m.Tiers) != 5 {
		t.Fatalf("unexpected matrix: %d features, %d tiers", len(m.Features), len(m.Tiers))
	}
	tiers := map[string]bool{}
	for _, tr := range m.Tiers {
		tiers[tr.ID] = true
	}
	for _, f := range m.Features {
		for _, mech := range f.Android.Mechanisms {
			if !tiers[mech.Tier] {
				t.Errorf("%s: unknown tier %q", f.ID, mech.Tier)
			}
		}
	}
}
