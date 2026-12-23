package exestamp

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sassoftware/relic/v8/lib/authenticode"

	"github.com/Cerothen/themis/server/internal/exestamp/exetest"
)

func TestSign(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test apps"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
	cert, _ := x509.ParseCertificate(der)

	exe := exetest.Program("w26.12.220900")
	if v, err := Version(exe); v != "w26.12.220900" || err != nil {
		t.Fatalf("version %q, %v", v, err)
	}
	if _, err := Version([]byte("MZ something")); err != ErrNotAgent {
		t.Fatalf("another file: %v", err)
	}
	plain, err := Sign(t.Context(), exe, nil, cert, key)
	if err != nil {
		t.Fatal(err)
	}
	if Settings(plain) != nil {
		t.Error("settings out of nowhere")
	}
	// Signing a signed one again replaces everything.
	set := []byte(`{"server":"https://home.example"}`)
	one, err := Sign(t.Context(), plain, set, cert, key)
	if err != nil {
		t.Fatal(err)
	}
	two, err := Sign(t.Context(), one, []byte(`{"server":"b"}`), cert, key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(Settings(one), set) || string(Settings(two)) != `{"server":"b"}` || max(len(one), len(two))-min(len(one), len(two)) > 16 { // a signature's own length varies
		t.Errorf("settings %q, then %q; %d and %d bytes", Settings(one), Settings(two), len(one), len(two))
	}
	for name, b := range map[string][]byte{"plain": plain, "one": one, "two": two} {
		sigs, err := authenticode.VerifyPE(bytes.NewReader(b), false)
		if err != nil || len(sigs) != 1 {
			t.Fatalf("%s: %d signatures, %v", name, len(sigs), err)
		}
	}
	bad := bytes.Clone(one)
	bad[len(exe)+40]++ // in the settings
	if _, err := authenticode.VerifyPE(bytes.NewReader(bad), false); err == nil {
		t.Error("changed settings pass")
	}
	// A second opinion where there is one.
	tool, err := exec.LookPath("osslsigncode")
	if err != nil {
		return
	}
	dir := t.TempDir()
	file, ca := filepath.Join(dir, "a.exe"), filepath.Join(dir, "ca.pem")
	_ = os.WriteFile(file, one, 0o600)
	_ = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	out, err := exec.Command(tool, "verify", "-CAfile", ca, "-in", file).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Signature verification: ok") {
		t.Errorf("osslsigncode: %v\n%s", err, out)
	}
}
