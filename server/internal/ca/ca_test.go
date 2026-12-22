package ca

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/seal"
	"github.com/Cerothen/themis/server/internal/store"
)

func setup(t *testing.T) (*Authority, *sql.DB, string, time.Time) {
	t.Helper()
	dir := t.TempDir()
	d, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s, err := seal.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	a, err := LoadOrCreate(dir, "Test", s, now)
	if err != nil {
		t.Fatal(err)
	}
	return a, d, dir, now
}

func csr(t *testing.T) ([]byte, *ecdsa.PrivateKey) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "x"}}, k)
	if err != nil {
		t.Fatal(err)
	}
	return der, k
}

func TestDeviceLifecycle(t *testing.T) {
	ctx := context.Background()
	a, d, dir, now := setup(t)
	req, key := csr(t)
	c, err := a.Issue(ctx, d, "dev1", req, now)
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.Verify(ctx, d, c.Raw, now.Add(time.Hour))
	if err != nil || s.DeviceID != "dev1" || s.Renew {
		t.Fatalf("fresh: %+v %v", s, err)
	}
	if s, _ = a.Verify(ctx, d, c.Raw, now.Add(200*24*time.Hour)); !s.Renew || s.Lapsed {
		t.Fatalf("half-life: %+v", s)
	}
	if s, err = a.Verify(ctx, d, c.Raw, now.Add(400*24*time.Hour)); err != nil || !s.Lapsed {
		t.Fatalf("lapsed: %+v %v", s, err)
	}
	if _, err = a.Verify(ctx, d, c.Raw, now.Add(800*24*time.Hour)); !errors.Is(err, ErrExpired) {
		t.Fatalf("beyond grace: %v", err)
	}

	// Challenge proves key possession.
	ch := NewChallenge()
	h := sha256.Sum256(ch)
	sig, _ := ecdsa.SignASN1(rand.Reader, key, h[:])
	if err := VerifyChallenge(c.Raw, ch, sig); err != nil {
		t.Fatal(err)
	}
	if VerifyChallenge(c.Raw, NewChallenge(), sig) == nil {
		t.Fatal("wrong challenge accepted")
	}

	// Renew from a lapsed certificate, then survive a restart and a rotation.
	req2, _ := csr(t)
	c2, err := a.Renew(ctx, d, c.Raw, req2, now.Add(400*24*time.Hour))
	if err != nil || c2.Subject.CommonName != "dev1" {
		t.Fatal("renew:", err)
	}
	s2, _ := seal.Load(dir)
	b, err := LoadOrCreate(dir, "Test", s2, now.Add(401*24*time.Hour))
	if err != nil || b.Info().Fingerprint != a.Info().Fingerprint {
		t.Fatal("reload:", err)
	}
	if err := b.Rotate(now.Add(402 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Verify(ctx, d, c2.Raw, now.Add(403*24*time.Hour)); err != nil {
		t.Fatal("old-CA cert after rotation:", err)
	}

	// Revoked certificates neither verify nor renew.
	if err := b.Revoke(ctx, d, "dev1", "offboard", now); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Verify(ctx, d, c2.Raw, now.Add(403*24*time.Hour)); !errors.Is(err, ErrRevoked) {
		t.Fatal("revoked verified:", err)
	}
	if _, err := b.Renew(ctx, d, c2.Raw, req2, now.Add(403*24*time.Hour)); !errors.Is(err, ErrRevoked) {
		t.Fatal("revoked renewed:", err)
	}

	// A certificate from another CA is refused.
	o, od, _, _ := setup(t)
	oc, _ := o.Issue(ctx, od, "dev1", req, now)
	if _, err := b.Verify(ctx, d, oc.Raw, now); !errors.Is(err, ErrInvalid) {
		t.Fatal("foreign cert:", err)
	}
}

func TestSignedResponsesAcrossRotation(t *testing.T) {
	a, _, _, now := setup(t)
	pinned := a.cert
	body := []byte(`{"ok":true}`)
	check := func(at time.Time) error {
		sig, err := a.SignResponse("GET", "/api/device/v1/bundle", body, "n1", at)
		if err != nil {
			return err
		}
		return VerifyResponse(a.ServerChain(), pinned, "GET", "/api/device/v1/bundle", body, "n1", at, at, sig)
	}
	if err := check(now); err != nil {
		t.Fatal(err)
	}
	if err := a.Rotate(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := check(now.Add(2 * time.Hour)); err != nil {
		t.Fatal("after rotation:", err)
	}
	sig, _ := a.SignResponse("GET", "/p", body, "n1", now)
	if VerifyResponse(a.ServerChain(), pinned, "GET", "/p", []byte("tampered"), "n1", now, now, sig) == nil {
		t.Fatal("tampered body accepted")
	}
	if VerifyResponse(a.ServerChain(), pinned, "GET", "/p", body, "n1", now, now.Add(time.Hour), sig) == nil {
		t.Fatal("stale response accepted")
	}
}

func TestReconnect(t *testing.T) {
	ctx := context.Background()
	a, d, _, now := setup(t)
	r, isNew, err := HandleUnknown(ctx, d, Request{DeviceID: "gone", Fingerprint: "f", OS: "android"}, now)
	if err != nil || !isNew {
		t.Fatal(err)
	}
	if r2, isNew, _ := HandleUnknown(ctx, d, Request{DeviceID: "gone", Fingerprint: "f", OS: "android"}, now); isNew || r2.ID != r.ID {
		t.Fatal("second contact made a new request")
	}
	if _, err := a.Reject(ctx, d, r.ID, "", now); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(ctx, d, r.ID, "", now); !errors.Is(err, ErrNotPending) {
		t.Fatal("decided twice:", err)
	}
}
