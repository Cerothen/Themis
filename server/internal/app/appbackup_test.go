package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// zipped packs an app's parts the way a device does.
func zipped(t *testing.T, parts ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i, p := range parts {
		name := "base.apk"
		if i > 0 {
			name = fmt.Sprintf("split_config.%d.apk", i)
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(p)
	}
	_ = z.Close()
	return b.Bytes()
}

// An app of a device goes to the library in one file, and from there to another device.
func TestBackupApp(t *testing.T) {
	a, c := startWithAdmin(t)
	small, err := os.ReadFile("testdata/small.apk")
	if err != nil {
		t.Fatal(err)
	}
	probe := putSoftware(t, c, "small.apk", small, nil, 201)
	pkg := probe["packageName"].(string)
	c.do("DELETE", "/api/v1/app-files/"+probe["id"].(string), nil, 204, nil)

	d, other := enrolTablet(t, c), enrolTablet(t, c)
	const v = "/api/device/v1"
	d.do("PUT", v+"/apps", obj{"apps": []obj{{"package": pkg, "label": "Small Game", "launchable": true}, {"package": "org.wrong", "label": "Wrong", "launchable": true}}}, 200, nil)
	ask := func(pkg string, code int) (out obj) {
		t.Helper()
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "backup_app", "payload": obj{"package": pkg, "name": "Made up"}}, code, &out)
		return out
	}
	ask("org.missing", 422)
	ask("../etc", 422)
	ask("io.github.cerothen.themis", 422)

	const chunk = 1 << 20
	put := func(as *tablet, id string, at, total int, part []byte, want int) int {
		t.Helper()
		var r struct{ Received int }
		raw := as.raw("PUT", fmt.Sprintf("%s/app-backups/%s?offset=%d&total=%d", v, id, at, total), "application/octet-stream", part, want)
		if want == 200 {
			if err := jsonInto(raw, &r); err != nil {
				t.Fatal(err)
			}
		}
		return r.Received
	}
	send := func(id string, file []byte) {
		t.Helper()
		for at := 0; at < len(file); {
			at = put(d, id, at, len(file), file[at:min(len(file), at+chunk)], 200)
		}
	}
	end := func(id string, ok bool, result obj) obj {
		t.Helper()
		d.do("POST", v+"/commands/"+id+"/result", obj{"ok": ok, "result": result}, 204, nil)
		var cmd obj
		c.do("GET", "/api/v1/devices/"+d.id+"/commands/"+id, nil, 200, &cmd)
		if _, err := os.Stat(filepath.Join(a.Cfg.DataDir, "media", "transfers", id)); !os.IsNotExist(err) {
			t.Error("the parts stayed on the server")
		}
		return cmd
	}
	sum := func(b []byte) obj { h := sha256.Sum256(b); return obj{"sha256": hex.EncodeToString(h[:])} }
	library := func() (l []obj) {
		t.Helper()
		c.do("GET", "/api/v1/app-files", nil, 200, &l)
		return l
	}

	// In parts, with an answer that got lost and a part that comes twice.
	split := zipped(t, small, bytes.Repeat([]byte("x"), 2*chunk))
	cmd := ask(pkg, 201)
	id := cmd["id"].(string)
	if p := cmd["payload"].(obj); p["name"] != "Small Game" {
		t.Errorf("payload: %v", p)
	}
	put(other, id, 0, 5, []byte("hello"), 404)
	put(d, id, 0, 3, []byte("hello"), 422)
	put(d, id, 0, 3<<30, []byte("hello"), 422)
	put(d, id, 0, len(split), []byte("from before a restart"), 200)
	put(d, id, 0, len(split), split[:chunk], 200)
	if got := put(d, id, 0+5, len(split), split[5:chunk], 200); got != chunk {
		t.Errorf("goes on at %d", got)
	}
	for at := chunk; at < len(split); {
		at = put(d, id, at, len(split), split[at:min(len(split), at+chunk)], 200)
	}
	done := end(id, true, sum(split))
	l := library()
	if done["status"] != "done" || len(l) != 1 {
		t.Fatalf("%v %v", done, l)
	}
	f := l[0]
	if f["name"] != "Small Game" || f["packageName"] != pkg || f["active"] != true || filepath.Ext(f["fileName"].(string)) != ".apks" || done["result"].(obj)["fileId"] != f["id"] {
		t.Errorf("library: %v, result: %v", f, done["result"])
	}
	put(d, id, 0, 5, []byte("hello"), 404) // it is over

	// Another device gets exactly this file.
	c.do("POST", "/api/v1/devices/"+other.id+"/commands", obj{"kind": "install_app", "payload": obj{"source": "file", "id": f["id"]}}, 201, nil)
	if got := other.raw("GET", v+"/app-files/"+f["id"].(string), "", nil, 200); !bytes.Equal(got, split) {
		t.Error("the other device got another file")
	}

	// The same again adds nothing; a whole app stays an .apk and is a second version.
	id = ask(pkg, 201)["id"].(string)
	send(id, split)
	if r := end(id, true, sum(split)); r["status"] != "done" || r["result"].(obj)["fileId"] != f["id"] || len(library()) != 1 {
		t.Errorf("again: %v", r)
	}
	id = ask(pkg, 201)["id"].(string)
	send(id, small)
	if r := end(id, true, sum(small)); r["status"] != "done" || len(library()) != 2 {
		t.Errorf("whole: %v", r)
	}

	// What isn't the app that was asked for, or didn't arrive, is not kept.
	for name, try := range map[string]struct {
		pkg    string
		file   []byte
		ok     bool
		result obj
	}{
		"another app": {"org.wrong", small, true, sum(small)},
		"damaged":     {pkg, split, true, sum(small)},
		"no app":      {pkg, []byte("hello"), true, sum([]byte("hello"))},
		"nothing":     {pkg, nil, true, sum(nil)},
		"gave up":     {pkg, split[:chunk], false, obj{"error": "no space"}},
	} {
		id := ask(try.pkg, 201)["id"].(string)
		send(id, try.file)
		if r := end(id, try.ok, try.result); r["status"] != "failed" || r["result"].(obj)["error"] == "" || len(library()) != 2 {
			t.Errorf("%s: %v", name, r)
		} else {
			t.Log(name, r["result"])
		}
	}
}
