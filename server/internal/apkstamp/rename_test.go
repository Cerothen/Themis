package apkstamp

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

type attr struct{ name, value string }

type tag struct {
	name  string
	attrs []attr
}

// manifest compiles elements the way aapt does, as far as Rename looks at them.
func manifest(tags ...tag) []byte {
	var texts []string
	index := func(s string) uint32 {
		for i, t := range texts {
			if t == s {
				return uint32(i)
			}
		}
		texts = append(texts, s)
		return uint32(len(texts) - 1)
	}
	head := func(kind, header, size int) []byte {
		b := binary.LittleEndian.AppendUint16(nil, uint16(kind))
		b = binary.LittleEndian.AppendUint16(b, uint16(header))
		return append(b, u32(uint32(size))...)
	}
	var body []byte
	for _, e := range tags {
		n := len(e.attrs)
		body = append(body, concat(head(chunkElementStart, 16, 36+20*n), u32(1), u32(noString), u32(noString), u32(index(e.name)),
			[]byte{20, 0, 20, 0, byte(n), 0, 0, 0, 0, 0, 0, 0})...)
		for _, a := range e.attrs {
			v := index(a.value)
			body = append(body, concat(u32(noString), u32(index(a.name)), u32(v), []byte{8, 0, 0, typeString}, u32(v))...)
		}
	}
	var offsets, data []byte
	for _, s := range texts {
		offsets = append(offsets, u32(uint32(len(data)))...)
		u := utf16.Encode([]rune(s))
		data = binary.LittleEndian.AppendUint16(data, uint16(len(u)))
		for _, c := range append(u, 0) {
			data = binary.LittleEndian.AppendUint16(data, c)
		}
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	pool := concat(head(chunkStrings, 28, 28+len(offsets)+len(data)), u32(uint32(len(texts))), u32(0), u32(0), u32(uint32(28+len(offsets))), u32(0), offsets, data)
	return concat(head(chunkXML, 8, 8+len(pool)+len(body)), pool, body)
}

func agentManifest(admin bool) []byte {
	permission := "android.permission.DUMP"
	if admin {
		permission = deviceAdmin
	}
	return manifest(
		tag{"manifest", []attr{{"package", "org.old"}}},
		tag{"permission", []attr{{"name", "org.old.OWN"}}},
		tag{"uses-permission", []attr{{"name", "org.old.OWN"}}},
		tag{"uses-permission", []attr{{"name", "org.old.other.FOREIGN"}}},
		tag{"application", []attr{{"name", "org.old.App"}}},
		tag{"receiver", []attr{{"name", ".Admin"}, {"permission", permission}}},
		tag{"provider", []attr{{"name", "x.Provider"}, {"authorities", "org.old.files;org.older.files"}}},
		tag{"meta-data", []attr{{"name", "x"}, {"value", "org.old.files"}}},
	)
}

func values(t *testing.T, b []byte) string {
	t.Helper()
	root, _ := chunkAt(b, 0)
	if int(root.size) != len(b) {
		t.Fatal("wrong size of the file")
	}
	pool, _ := chunkAt(b, 8)
	texts, err := readStrings(b[8 : 8+pool.size])
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for at := 8 + int(pool.size); at < len(b); {
		c, ok := chunkAt(b, at)
		if !ok {
			t.Fatal("broken chunk")
		}
		for i := range int(binary.LittleEndian.Uint16(b[at+28:])) {
			a := at + 36 + 20*i
			v := binary.LittleEndian.Uint32(b[a+16:])
			if binary.LittleEndian.Uint32(b[a+8:]) != v {
				t.Fatal("raw and typed values differ")
			}
			out = append(out, texts[v])
		}
		at += int(c.size)
	}
	return strings.Join(out, " ")
}

func TestRenameManifest(t *testing.T) {
	out, from, err := renameManifest(agentManifest(true), "app.new")
	if err != nil || from != "org.old" {
		t.Fatal(from, err)
	}
	want := "app.new app.new.OWN app.new.OWN org.old.other.FOREIGN org.old.App org.old.Admin " + deviceAdmin + " x.Provider app.new.files;org.older.files x org.old.files"
	if got := values(t, out); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// A renamed app can be renamed again.
	if out, from, err = renameManifest(out, "app.newer"); err != nil || from != "app.new" || !strings.HasPrefix(values(t, out), "app.newer app.newer.OWN") {
		t.Fatal(from, err)
	}
	if _, _, err := renameManifest(agentManifest(false), "app.new"); !errors.Is(err, ErrNotAgent) {
		t.Fatal("an app that manages nothing was taken", err)
	}
	b := agentManifest(true)
	for i := range b {
		// Whatever a damaged file holds, it is refused or read, never a crash.
		_, _, _ = renameManifest(b[:i], "app.new")
		c := bytes.Clone(b)
		c[i] ^= 0xff
		_, _, _ = renameManifest(c, "app.new")
	}
}

func TestRename(t *testing.T) {
	name := utf16.Encode([]rune("org.old"))
	table := concat([]byte{2, 0, 12, 0}, u32(12+288), u32(1), []byte{0, 2, 0x20, 1}, u32(288), u32(0x7f), make([]byte, 276))
	for i, c := range name {
		binary.LittleEndian.PutUint16(table[24+2*i:], c)
	}
	var in bytes.Buffer
	zw := zip.NewWriter(&in)
	put := func(name string, method uint16, b []byte) {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		_, _ = w.Write(b)
	}
	put("META-INF/OLD.SF", zip.Deflate, []byte("x"))
	put("META-INF/services/a", zip.Deflate, []byte("kept"))
	put("AndroidManifest.xml", zip.Deflate, agentManifest(true))
	put("a", zip.Store, []byte("one"))
	put("lib/x86/b.so", zip.Store, []byte("two"))
	put("resources.arsc", zip.Store, table)
	_ = zw.Close()

	if _, err := Rename(in.Bytes(), "Bad Name"); err == nil {
		t.Fatal("bad name taken")
	}
	out, err := Rename(in.Bytes(), "app.new")
	if err != nil {
		t.Fatal(err)
	}
	files := zipFiles(t, out)
	if len(files) != 5 || files["META-INF/services/a"] != "kept" || files["a"] != "one" || files["lib/x86/b.so"] != "two" {
		t.Fatalf("entries: %v", files)
	}
	if u := utf16.Encode([]rune("app.new")); !bytes.Contains([]byte(files["resources.arsc"]), concat(func() (b []byte) {
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		return
	}())) {
		t.Fatal("the resource table kept its name")
	}
	zr, _ := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	for _, f := range zr.File {
		at, _ := f.DataOffset()
		if to := map[string]int64{"a": 4, "resources.arsc": 4, "lib/x86/b.so": 16384}[f.Name]; to != 0 && at%to != 0 {
			t.Errorf("%s starts at %d", f.Name, at)
		}
	}
}
