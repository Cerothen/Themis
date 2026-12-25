package api

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
)

// The same signed answer the server's and the Android agent's tests use.
func TestSignedAnswer(t *testing.T) {
	var f struct {
		CA, Method, Path, Body, Nonce, Signature, Device string
		Chain                                            []string
		Time                                             int64
	}
	b, err := os.ReadFile("../../../shared/fixtures/signed-response.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	id, err := Identity(decode(f.Chain), f.CA)
	if err != nil {
		t.Fatal(err)
	}
	at := strconv.FormatInt(f.Time, 10)
	if err := Check(id, f.Method, f.Path, SHA256([]byte(f.Body)), f.Nonce, at, f.Signature); err != nil {
		t.Fatal(err)
	}
	if err := Check(id, f.Method, f.Path, SHA256([]byte(f.Body+" ")), f.Nonce, at, f.Signature); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("a changed body passed: %v", err)
	}
	if _, err := Identity(decode(f.Chain), SHA256(nil)); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("another authority passed: %v", err)
	}
	if _, err := Identity(decode(f.Chain[:1]), f.CA); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("a chain without the authority passed: %v", err)
	}
	if _, err := Identity(append(decode([]string{f.Device}), decode(f.Chain[1:])...), f.CA); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("a device of the same server passed for it: %v", err)
	}
}
