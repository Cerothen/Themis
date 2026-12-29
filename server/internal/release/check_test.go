package release

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

var le = binary.LittleEndian

// chunk is a piece of Android's binary format: kind, size of the header, size, and what is in it.
func chunk(kind, header int, body []byte) []byte {
	b := le.AppendUint16(le.AppendUint16(nil, uint16(kind)), uint16(header))
	return append(le.AppendUint32(b, uint32(8+len(body))), body...)
}

func words(n ...uint32) (b []byte) {
	for _, v := range n {
		b = le.AppendUint32(b, v)
	}
	return b
}

// pool holds texts in UTF-8, or says that it holds count of them.
func pool(count int, texts ...string) []byte {
	var at, body []byte
	for _, s := range texts {
		at = le.AppendUint32(at, uint32(len(body)))
		body = append(body, 0x80|byte(len(s)>>8), byte(len(s)), 0x80|byte(len(s)>>8), byte(len(s)))
		body = append(append(body, s...), 0)
	}
	return chunk(1, 28, append(append(words(uint32(count), 0, 1<<8, uint32(28+len(at)), 0), at...), body...))
}

func packed(t *testing.T, manifest, table []byte) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "x.apk")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for name, b := range map[string][]byte{"AndroidManifest.xml": manifest, "resources.arsc": table} {
		w, _ := z.Create(name)
		_, _ = w.Write(b)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return file
}

// A device can send any file as an app. A small one must not take the server's memory or time.
func TestInspectHostile(t *testing.T) {
	good, table := parts(t, "../app/testdata/small.apk")
	long := strings.Repeat("x", 30000)
	element := chunk(0x0102, 16, append(words(0, 0xffffffff, 0xffffffff, 1, 20<<16|20, 60000, 0), bytes.Repeat(words(0xffffffff, 1, 0, 0, 0), 60000)...))
	same := words()
	for range 100000 {
		same = le.AppendUint32(same, 0)
	}
	overlap := chunk(1, 28, append(append(words(100000, 0, 1<<8, uint32(28+len(same)), 0), same...), append([]byte{0xff, 0xff, 0xff, 0xff}, bytes.Repeat([]byte("x"), 32767)...)...))
	for name, file := range map[string]string{
		"four billion strings":         packed(t, chunk(3, 8, pool(0xffffffff)), table),
		"a string of gigabytes":        packed(t, chunk(3, 8, chunk(1, 28, append(words(1, 0, 0, 32, 0, 0), 0xff, 0xff, 0xff, 0xff))), table),
		"one string for all":           packed(t, good, chunk(2, 12, append(words(1), overlap...))),
		"one string in each":           packed(t, chunk(3, 8, append(pool(2, long, "a"), element...)), table),
		"a chunk of nothing":           packed(t, good, append(words(12<<16|2, 1<<30, 1), words(0, 0, 0, 0)...)),
		"four billion entries":         packed(t, good, chunk(2, 12, append(words(1), packageOf(chunk(0x0201, 84, append(words(1, 0xffffffff, 84), make([]byte, 80)...)))...))),
		"gigabytes in a few kilobytes": packed(t, append(bytes.Clone(good), make([]byte, 300<<20)...), table),
		"nothing":                      packed(t, nil, nil),
	} {
		t.Run(name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			defer debug.SetMemoryLimit(debug.SetMemoryLimit(2 << 30))
			done := make(chan error, 1)
			go func() {
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("panic: %v", p)
						done <- nil
					}
				}()
				_, err := Inspect(file)
				done <- err
			}()
			select {
			case err := <-done:
				if err == nil {
					t.Error("taken for an app")
				}
				t.Log(err)
			case <-time.After(10 * time.Second):
				t.Fatal("never ends")
			}
			runtime.ReadMemStats(&after)
			if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 700 {
				t.Errorf("took %d MB", mb)
			}
		})
	}
	if _, err := Inspect("../app/testdata/small.apk"); err != nil {
		t.Error(err)
	}
}

func packageOf(types []byte) []byte {
	names := pool(0)
	head := append(words(127), make([]byte, 256)...)
	at := uint32(8 + len(head) + 16)
	return chunk(0x0200, int(at)+len(names), append(append(append(head, words(at, 0, at, 0)...), names...), types...))
}

func parts(t *testing.T, file string) (manifest, table []byte) {
	t.Helper()
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if manifest, err = entry(&z.Reader, "AndroidManifest.xml"); err != nil {
		t.Fatal(err)
	}
	if table, err = entry(&z.Reader, "resources.arsc"); err != nil {
		t.Fatal(err)
	}
	return manifest, table
}

// Whatever is changed in an app, reading it ends well and soon.
func TestInspectDamaged(t *testing.T) {
	manifest, table := parts(t, "../app/testdata/small.apk")
	r := rand.New(rand.NewPCG(1, 2))
	odd := []uint32{0, 1, 7, 0x7fff, 0x8000, 0xffff, 1 << 20, 0x7fffffff, 0x80000000, 0xfffffff0, 0xffffffff}
	read := 0
	for range 3000 {
		m, a := bytes.Clone(manifest), bytes.Clone(table)
		for range 1 + r.IntN(3) {
			b := m
			if r.IntN(2) == 0 {
				b = a
			}
			le.PutUint32(b[r.IntN(len(b)/4)*4:], odd[r.IntN(len(odd))])
		}
		start := time.Now()
		if _, err := Inspect(packed(t, m, a)); err == nil {
			read++
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("took %v", d)
		}
	}
	if read == 0 {
		t.Error("the check refuses everything")
	}
}
