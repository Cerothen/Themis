package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
)

func TestNames(t *testing.T) {
	cases := map[string][2]string{
		"dataDir":          {"data-dir", "THEMIS_DATA_DIR"},
		"auth.oidc.issuer": {"auth-oidc-issuer", "THEMIS_AUTH_OIDC_ISSUER"},
		"listen.certFile":  {"listen-cert-file", "THEMIS_LISTEN_CERT_FILE"},
	}
	for key, want := range cases {
		if got := FlagName(key); got != want[0] {
			t.Errorf("FlagName(%q) = %q, want %q", key, got, want[0])
		}
		if got := EnvName(key); got != want[1] {
			t.Errorf("EnvName(%q) = %q, want %q", key, got, want[1])
		}
	}
}

func TestLoadPriority(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "themis.yaml")
	yml := "dataDir: " + dir + "\nlisten:\n  address: \":7000\"\nauth:\n  oidc:\n    issuer: https://from-file\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("THEMIS_LISTEN_ADDRESS", ":7001")
	t.Setenv("THEMIS_TRUSTED_PROXIES", "10.0.0.0/8, 192.168.0.0/16")

	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	RegisterFlags(fs)
	if err := fs.Parse([]string{"--config", path, "--auth-oidc-issuer", "https://from-flag"}); err != nil {
		t.Fatal(err)
	}
	c, used, err := Load(fs)
	if err != nil {
		t.Fatal(err)
	}
	if used != path {
		t.Errorf("config path = %q", used)
	}
	if c.Listen.Address != ":7001" {
		t.Errorf("env should beat file: %q", c.Listen.Address)
	}
	if c.Auth.OIDC.Issuer != "https://from-flag" {
		t.Errorf("flag should beat file: %q", c.Auth.OIDC.Issuer)
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[1] != "192.168.0.0/16" {
		t.Errorf("list from env: %v", c.TrustedProxies)
	}
	if !c.Auth.Builtin.Enabled || c.Auth.ForwardAuth.UserHeader != "Remote-User" {
		t.Errorf("defaults lost: %+v", c.Auth)
	}
}

func TestDataDirRequired(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, _, err := Load(nil); err == nil {
		t.Fatal("expected error without dataDir")
	}
}

func TestLockedSignIn(t *testing.T) {
	for yml, want := range map[string]Locked{
		"auth:\n  oidc:\n    enabled: false\n  forwardAuth:\n    enabled: false\n": {},
		"auth:\n  oidc:\n    enabled: true\n    clientSecretFile: /nowhere\n":      {OIDC: true},
		"auth:\n  forwardAuth:\n    userHeader: X-User\n":                          {ForwardAuth: true},
	} {
		path := filepath.Join(t.TempDir(), "t.yaml")
		if err := os.WriteFile(path, []byte("dataDir: "+t.TempDir()+"\n"+yml), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("THEMIS_CONFIG", path)
		c, _, err := Load(nil)
		if err != nil || c.Locked != want {
			t.Errorf("%s: %+v, %v", yml, c.Locked, err)
		}
	}
}
