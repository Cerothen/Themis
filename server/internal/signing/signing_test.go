package signing

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/seal"
)

// The keys in testdata were made for these tests: a keystore by keytool and a bare key by openssl.
func TestKey(t *testing.T) {
	dir := t.TempDir()
	s, _ := seal.Load(dir)
	open := func() *Key { return New(dir, "Test", s, time.Now) }
	first, err := open().Info()
	if err != nil || first.Provided || first.Algorithm != "RSA 3072" {
		t.Fatalf("%+v %v", first, err)
	}
	k := open()
	if again, err := k.Info(); err != nil || again.Fingerprint != first.Fingerprint {
		t.Fatalf("the key changed at a restart: %+v %v", again, err)
	}
	store, _ := os.ReadFile("testdata/studio.p12")
	if err := k.Provide(store, "wrong"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := k.Provide([]byte("nonsense"), ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nonsense: %v", err)
	}
	if again, _ := k.Info(); again.Fingerprint != first.Fingerprint {
		t.Fatal("a refused key replaced the old one")
	}
	if err := k.Provide(store, "secret1"); err != nil {
		t.Fatal(err)
	}
	if i, err := open().Info(); err != nil || !i.Provided || i.Subject != "CN=Test" || i.Algorithm != "RSA 2048" {
		t.Fatalf("%+v %v", i, err)
	}
	bare, _ := os.ReadFile("testdata/ec.pem")
	if err := k.Provide(bare, ""); err != nil {
		t.Fatal(err)
	}
	if i, err := open().Info(); err != nil || !i.Provided || i.Algorithm != "EC P-256" {
		t.Fatalf("%+v %v", i, err)
	}
	if err := k.Renew(); err != nil {
		t.Fatal(err)
	}
	if i, _ := open().Info(); i.Provided || i.Fingerprint == first.Fingerprint {
		t.Fatalf("not a new key: %+v", i)
	}
}

// Every key used before goes on vouching for the current one, also when an old one comes back.
func TestHistory(t *testing.T) {
	dir := t.TempDir()
	s, _ := seal.Load(dir)
	open := func() *Key { return New(dir, "Test", s, time.Now) }
	names := func() (string, []string) {
		first, all, err := open().History()
		if err != nil {
			t.Fatal(err)
		}
		var l []string
		for _, p := range all {
			l = append(l, Fingerprint(p.Cert))
		}
		return Fingerprint(first.Cert), l
	}
	store, _ := os.ReadFile("testdata/studio.p12")
	if err := open().Provide(store, "secret1"); err != nil {
		t.Fatal(err)
	}
	first, l := names()
	if len(l) != 2 || l[0] != first {
		t.Fatalf("the key made at the start must vouch for the provided one: %v", l)
	}
	if err := open().Provide(store, "secret1"); err != nil {
		t.Fatal(err)
	}
	if _, l := names(); len(l) != 2 {
		t.Fatalf("the same key again is no change: %v", l)
	}
	provided := l[1]
	if err := open().Renew(); err != nil {
		t.Fatal(err)
	}
	if err := open().Provide(store, "secret1"); err != nil {
		t.Fatal(err)
	}
	f, l := names()
	if f != first || len(l) != 3 || l[2] != provided || l[0] != first {
		t.Fatalf("a key that came back belongs at the end, once: %v", l)
	}
}
