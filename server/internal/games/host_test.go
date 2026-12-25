package games

import (
	"archive/tar"
	"bytes"
	"os"
	"regexp"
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

// The examples in the specification must work as they stand: people and AI assistants copy them.
func TestSpecExamples(t *testing.T) {
	b, err := os.ReadFile("../../../docs/spec/game-packages.md")
	if err != nil {
		t.Skip("docs not present")
	}
	var manifests, pages [][]byte
	for _, m := range regexp.MustCompile("(?s)\n```(json|html)\n(.*?)\n```").FindAllSubmatch(b, -1) {
		switch {
		case string(m[1]) == "html":
			pages = append(pages, m[2])
		case bytes.Contains(m[2], []byte(`"specVersion"`)):
			manifests = append(manifests, m[2])
		}
	}
	if len(manifests) != 2 || len(pages) != 1 {
		t.Fatalf("found %d manifests and %d pages", len(manifests), len(pages))
	}
	for _, mf := range manifests {
		m, _, err := Unpack(zipOf(t, file{"manifest.json", mf}, file{"index.html", pages[0]}, file{"preview.png", testPNG(t, 960, 720)}))
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Notes) != 0 || len(m.Permissions) == 0 || len(m.SettingsSchema) == 0 {
			t.Errorf("%s: %+v", m.ID, m)
		}
	}
}
