package version

import "testing"

func TestHandshake(t *testing.T) {
	old := Version
	defer func() { Version = old }()
	Version = "s26.12.211500"
	if h := Check("d26.12.211400", "s26.12.200000"); h.UpdateAgent || h.UpdateServer {
		t.Errorf("compatible: %+v", h)
	}
	if h := Check("d26.12.150000", ""); !h.UpdateAgent {
		t.Error("old agent must update")
	}
	if h := Check("d26.12.211400", "s27.01.010000"); !h.UpdateServer {
		t.Error("agent needs a newer server")
	}
	if Number("garbage") != -1 || Number("d0.0.0-dev") <= Number("d99.12.312359") {
		t.Error("number parsing")
	}
}
