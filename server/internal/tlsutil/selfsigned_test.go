package tlsutil

import (
	"crypto/sha256"
	"crypto/x509"
	"testing"
)

func TestEnsureSelfSigned(t *testing.T) {
	dir := t.TempDir()
	a, err := EnsureSelfSigned(dir, []string{"themis.local", "192.168.1.10"})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(a.Certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"themis.local", "192.168.1.10"} {
		if err := leaf.VerifyHostname(h); err != nil {
			t.Errorf("host %s: %v", h, err)
		}
	}

	// A device compares the authority in the answer with the fingerprint it pinned.
	if n := len(a.Certificate.Certificate); n != 2 {
		t.Fatalf("the server sends %d certificates, want its own and the authority", n)
	}
	if sum := sha256.Sum256(a.Certificate.Certificate[1]); colonHex(sum[:]) != a.CAFingerprint {
		t.Error("the second certificate is not the pinned authority")
	}

	// Same CA after reload, new server cert when hosts change.
	b, err := EnsureSelfSigned(dir, []string{"other.local"})
	if err != nil {
		t.Fatal(err)
	}
	if a.CAFingerprint != b.CAFingerprint {
		t.Error("CA changed on reload")
	}
	leafB, _ := x509.ParseCertificate(b.Certificate.Certificate[0])
	if leafB.VerifyHostname("other.local") != nil {
		t.Error("server cert not reissued for new host")
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(b.CAPEM)
	if _, err := leafB.Verify(x509.VerifyOptions{Roots: pool, DNSName: "other.local"}); err != nil {
		t.Errorf("chain: %v", err)
	}
}
