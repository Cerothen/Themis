package ca

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/seal"
)

var update = flag.Bool("update", false, "rewrite shared/fixtures/signed-response.json")

const signedFixture = "../../../shared/fixtures/signed-response.json"

// signedResponse is one signed answer, which the Kotlin agent's check is tested with.
type signedResponse struct {
	CA        string   `json:"ca"` // fingerprint
	Chain     []string `json:"chain"`
	Method    string   `json:"method"`
	Path      string   `json:"path"`
	Body      string   `json:"body"`
	Nonce     string   `json:"nonce"`
	Time      int64    `json:"time"`
	Signature string   `json:"signature"`
	// Device is the certificate of a device of the same server, which may never answer for it.
	Device string `json:"device"`
}

// noRecord stands in for the database.
type noRecord struct{ Querier }

func (noRecord) ExecContext(context.Context, string, ...any) (sql.Result, error) { return nil, nil }

func TestSignedResponseFixture(t *testing.T) {
	if *update {
		dir := t.TempDir()
		s, err := seal.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
		a, err := LoadOrCreate(dir, "Themis", s, at)
		if err != nil {
			t.Fatal(err)
		}
		f := signedResponse{CA: a.Info().Fingerprint, Method: "GET", Path: "/api/device/v1/bundle", Body: `{"version":2}`, Nonce: "nonce-1", Time: at.Unix()}
		for _, c := range a.ServerChain() {
			f.Chain = append(f.Chain, base64.StdEncoding.EncodeToString(c))
		}
		sig, err := a.SignResponse(f.Method, f.Path, []byte(f.Body), f.Nonce, at)
		if err != nil {
			t.Fatal(err)
		}
		f.Signature = base64.StdEncoding.EncodeToString(sig)
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		device, err := a.issueFor(t.Context(), noRecord{}, "device-1", &key.PublicKey, at)
		if err != nil {
			t.Fatal(err)
		}
		f.Device = base64.StdEncoding.EncodeToString(device.Raw)
		b, _ := json.MarshalIndent(f, "", "  ")
		if err := os.WriteFile(signedFixture, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(signedFixture)
	if err != nil {
		t.Fatal(err)
	}
	var f signedResponse
	if err := json.Unmarshal(b, &f); err != nil || len(f.Chain) < 2 {
		t.Fatal("bad fixture", err)
	}
	if want := "themis-response-v1"; string(ResponseMessage(f.Method, f.Path, []byte(f.Body), f.Nonce, time.Unix(f.Time, 0))[:len(want)]) != want {
		t.Fatal("message format changed: rerun with -update and change the agents")
	}

	// The reference check takes the server's certificate and refuses the device's.
	der := func(s string) []byte {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pinned, err := x509.ParseCertificate(der(f.Chain[len(f.Chain)-1]))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(f.Time, 0)
	if err := VerifyResponse([][]byte{der(f.Chain[0])}, pinned, f.Method, f.Path, []byte(f.Body), f.Nonce, at, at, der(f.Signature)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyResponse([][]byte{der(f.Device)}, pinned, f.Method, f.Path, []byte(f.Body), f.Nonce, at, at, der(f.Signature)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a device answered for the server: %v", err)
	}
}
