package apkstamp

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"io"
	"testing"
)

// fakeAPK builds a ZIP and inserts a signing block with a fake v2 pair,
// optionally padded to 4096 like apksigner does.
func fakeAPK(t *testing.T, withPadding bool) ([]byte, []byte) {
	t.Helper()
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "res/raw/a.txt"} {
		w, _ := zw.Create(name)
		_, _ = w.Write(bytes.Repeat([]byte(name), 50))
	}
	_ = zw.Close()
	z := zbuf.Bytes()
	eocd := findEOCD(z)
	cd := int64(binary.LittleEndian.Uint32(z[eocd+16:]))

	sig := make([]byte, 700)
	_, _ = rand.Read(sig)
	var body bytes.Buffer
	put := func(id uint32, v []byte) {
		_ = binary.Write(&body, binary.LittleEndian, uint64(len(v)+4))
		_ = binary.Write(&body, binary.LittleEndian, id)
		body.Write(v)
	}
	put(v2ID, sig)
	if withPadding {
		total := 8 + body.Len() + 24
		pad := 4096 - total%4096
		put(paddingID, make([]byte, pad-12))
	}
	size := uint64(body.Len() + 24)
	var out bytes.Buffer
	out.Write(z[:cd])
	_ = binary.Write(&out, binary.LittleEndian, size)
	out.Write(body.Bytes())
	_ = binary.Write(&out, binary.LittleEndian, size)
	out.WriteString(magic)
	newCD := out.Len()
	out.Write(z[cd:])
	b := out.Bytes()
	binary.LittleEndian.PutUint32(b[int64(newCD)+(eocd-cd)+16:], uint32(newCD))
	return b, sig
}

func zipFiles(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("zip unreadable: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		r, _ := f.Open()
		c, _ := io.ReadAll(r)
		r.Close()
		out[f.Name] = string(c)
	}
	return out
}

func TestStampRoundTrip(t *testing.T) {
	for _, padded := range []bool{false, true} {
		apk, sig := fakeAPK(t, padded)
		before := zipFiles(t, apk)
		if c, err := Read(apk); err != nil || c != nil {
			t.Fatalf("unstamped read: %v %v", c, err)
		}

		cfg := []byte(`{"url":"https://example.test","token":"abc"}`)
		out, err := Stamp(apk, cfg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Read(out)
		if err != nil || !bytes.Equal(got, cfg) {
			t.Fatalf("read back %q %v", got, err)
		}
		after := zipFiles(t, out)
		if len(after) != len(before) {
			t.Fatal("entries changed")
		}
		for k, v := range before {
			if after[k] != v {
				t.Fatalf("entry %s changed", k)
			}
		}
		// Entries before the block and the central directory are byte-identical.
		l0, _ := parse(apk)
		l1, _ := parse(out)
		if !bytes.Equal(apk[:l0.blockStart], out[:l1.blockStart]) {
			t.Fatal("ZIP entries section changed")
		}
		if !bytes.Equal(apk[l0.cdOffset:l0.eocdOffset+16], out[l1.cdOffset:l1.eocdOffset+16]) {
			t.Fatal("central directory changed")
		}
		var v2 []byte
		for _, p := range l1.pairs {
			if p.id == v2ID {
				v2 = p.value
			}
		}
		if !bytes.Equal(v2, sig) {
			t.Fatal("v2 signature pair changed")
		}
		if padded && (l1.cdOffset-l1.blockStart)%4096 != 0 {
			t.Fatalf("block not 4096-aligned: %d", l1.cdOffset-l1.blockStart)
		}

		// Restamping replaces, not appends.
		cfg2 := []byte(`{"token":"second"}`)
		out2, err := Stamp(out, cfg2)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := Read(out2); !bytes.Equal(got, cfg2) {
			t.Fatalf("restamp read %q", got)
		}
		l2, _ := parse(out2)
		n := 0
		for _, p := range l2.pairs {
			if p.id == ConfigID {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%d config pairs after restamp", n)
		}
	}
}

func TestRejects(t *testing.T) {
	if _, err := Stamp([]byte("not a zip at all, definitely"), nil); err == nil {
		t.Fatal("expected error for non-zip")
	}
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("a")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	if _, err := Stamp(zbuf.Bytes(), []byte("{}")); err != ErrNoSigningBlock {
		t.Fatalf("unsigned zip: %v", err)
	}
	apk, _ := fakeAPK(t, false)
	if _, err := Stamp(apk, make([]byte, MaxConfigSize+1)); err == nil {
		t.Fatal("expected size error")
	}
}
