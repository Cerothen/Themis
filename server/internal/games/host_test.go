package games

import (
	"archive/tar"
	"bytes"
	"os"
	"testing"
)

func TestHostScriptCopy(t *testing.T) {
	want, err := os.ReadFile("../../../shared/games/host.js")
	if err != nil {
		t.Skip("shared/games not present")
	}
	if string(want) != replayBridge {
		t.Fatal("internal/games/host.js is stale: run go generate ./...")
	}
}

// The example package in docs/ must stay a valid package for the newest spec.
func TestExamplePackage(t *testing.T) {
	dir := "../../../docs/examples/custom-game/hop"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("docs not present")
	}
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, e := range entries {
		b, err := os.ReadFile(dir + "/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(&tar.Header{Name: "hop/" + e.Name(), Mode: 0o644, Size: int64(len(b)), Typeflag: tar.TypeReg})
		w.Write(b)
	}
	w.Close()
	m, _, err := Unpack(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if m.SpecVersion != "3.0" || m.Replay != ReplayExact || len(m.Notes) != 0 {
		t.Fatalf("example manifest: %+v", m)
	}
}
