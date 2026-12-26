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

func pairOf(t *testing.T, k *signing.Key) signing.Pair {
	t.Helper()
	cert, key, err := k.Get()
	if err != nil {
		t.Fatal(err)
	}
	return signing.Pair{Cert: cert, Key: key}
}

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
	by := pairOf(t, key(t))
	apk, _ := fakeAPK(t, true)
	stamped, err := Stamp(apk, []byte("old"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Sign(stamped, by)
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
	b, err := Sign(apk, by)
	if err != nil || string(a) != string(b) {
		t.Fatalf("signature depends on the old block: %v", err)
	}
	if got, err := Stamp(a, []byte("new")); err != nil {
		t.Fatal(err)
	} else if c, _ := Read(got); string(c) != "new" {
		t.Fatalf("stamp = %q", c)
	}
}

// TestApksigner has Android's own tools check a renamed, signed and stamped app: set
// THEMIS_TEST_APK to the device app and ANDROID_BUILD_TOOLS to the SDK's build-tools.
func TestApksigner(t *testing.T) {
	src, tools := os.Getenv("THEMIS_TEST_APK"), os.Getenv("ANDROID_BUILD_TOOLS")
	if src == "" || tools == "" {
		t.Skip("THEMIS_TEST_APK and ANDROID_BUILD_TOOLS are not set")
	}
	apk, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	const name = "app.themis.uid0123456789abcdef0123456789abcdef"
	if apk, err = Rename(apk, name); err != nil {
		t.Fatal(err)
	}
	run := func(tool string, args ...string) string {
		t.Helper()
		out, err := exec.Command(filepath.Join(tools, tool), args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", tool, err, out)
		}
		return string(out)
	}
	own := key(t)
	check := func(step string) {
		t.Helper()
		first, all, err := own.History()
		if err != nil {
			t.Fatal(err)
		}
		signed, err := Sign(apk, first, all...)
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
		last := all[len(all)-1]
		for sdk, by := range map[string]signing.Pair{"26": first, "28": last, "36": last} {
			if out := run("apksigner", "verify", "--print-certs", "--min-sdk-version", sdk, "--max-sdk-version", sdk, f); !strings.Contains(out, signing.Fingerprint(by.Cert)) {
				t.Fatalf("%s on %s: another signer\n%s", step, sdk, out)
			}
		}
		if len(all) > 1 {
			if out := run("apksigner", "lineage", "--in", f, "--print-certs"); strings.Count(out, "certificate SHA-256 digest") != len(all) {
				t.Fatalf("%s: lineage\n%s", step, out)
			}
		}
		run("zipalign", "-c", "-P", "16", "4", f)
		if out := run("aapt2", "dump", "badging", f); !strings.Contains(out, "package: name='"+name+"'") {
			t.Fatal(out)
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
	if err := own.Renew(); err != nil {
		t.Fatal(err)
	}
	check("a third key")
}
