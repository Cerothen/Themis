package apkstamp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/seal"
	"github.com/Cerothen/themis/server/internal/signing"
)

func key(t *testing.T) *signing.Key {
	t.Helper()
	dir := t.TempDir()
	s, err := seal.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return signing.New(dir, "Test", s, time.Now)
}

func TestSignReplacesSignature(t *testing.T) {
	cert, k, err := key(t).Get()
	if err != nil {
		t.Fatal(err)
	}
	apk, _ := fakeAPK(t, true)
	stamped, err := Stamp(apk, []byte("old"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Sign(stamped, cert, k)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Read(a); err != nil || got != nil {
		t.Fatalf("the old stamp survived: %q %v", got, err)
	}
	if len(zipFiles(t, a)) != 3 {
		t.Fatal("entries changed")
	}
	// Same content, whatever was in the block before.
	b, err := Sign(apk, cert, k)
	if err != nil || string(a) != string(b) {
		t.Fatalf("signature depends on the old block: %v", err)
	}
	if got, err := Stamp(a, []byte("new")); err != nil {
		t.Fatal(err)
	} else if c, _ := Read(got); string(c) != "new" {
		t.Fatalf("stamp = %q", c)
	}
}

// TestApksigner has Android's own tool check a signed and stamped app: set THEMIS_TEST_APK to any
// APK and APKSIGNER to the tool in the SDK's build-tools.
func TestApksigner(t *testing.T) {
	src, tool := os.Getenv("THEMIS_TEST_APK"), os.Getenv("APKSIGNER")
	if src == "" || tool == "" {
		t.Skip("THEMIS_TEST_APK and APKSIGNER are not set")
	}
	apk, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	own := key(t)
	check := func(name string) {
		cert, k, err := own.Get()
		if err != nil {
			t.Fatal(err)
		}
		signed, err := Sign(apk, cert, k)
		if err != nil {
			t.Fatal(err)
		}
		if signed, err = Stamp(signed, []byte(`{"server":"x"}`)); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "a.apk")
		if err := os.WriteFile(f, signed, 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(tool, "verify", "--print-certs", f).CombinedOutput()
		if err != nil || !strings.Contains(string(out), signing.Fingerprint(cert)) {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	check("RSA")
	ec, err := os.ReadFile("../signing/testdata/ec.pem")
	if err != nil {
		t.Fatal(err)
	}
	if err := own.Provide(ec, ""); err != nil {
		t.Fatal(err)
	}
	check("EC")
}

