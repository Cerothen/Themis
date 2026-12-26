// Package config loads the server's core settings from defaults, a YAML
// file, environment variables and command-line flags, in that order of
// increasing priority.
//
// Every key can be set from the environment as THEMIS_<PATH> and from the
// command line as --<path>, where the path is the YAML key path with
// separators dropped and case ignored. For example auth.oidc.issuer is
// THEMIS_AUTH_OIDC_ISSUER and --auth-oidc-issuer.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/pflag"
)

// EnvPrefix is the prefix for environment variable overrides.
const EnvPrefix = "THEMIS_"

// Config is the full set of core settings.
type Config struct {
	DataDir        string    `koanf:"dataDir"`
	PublicURL      string    `koanf:"publicUrl"`
	Listen         Listen    `koanf:"listen"`
	TrustedProxies []string  `koanf:"trustedProxies"`
	Auth           Auth      `koanf:"auth"`
	Security       Security  `koanf:"security"`
	Log            Log       `koanf:"log"`
	Metrics        Metrics   `koanf:"metrics"`
	Alerts         Alerts    `koanf:"alerts"`
	Wake           Wake      `koanf:"wake"`
	Storage        Storage   `koanf:"storage"`
	Transfers      Transfers `koanf:"transfers"`
	Maps           Maps      `koanf:"maps"`
	Updates        Updates   `koanf:"updates"`
	Branding       Branding  `koanf:"branding"`
	// Locked says which sign-in settings came from the file, environment or flags;
	// the web app shows those but can't change them.
	Locked Locked `koanf:"-"`
}

// Branding is the product's own name, for as long as nobody sets another in the web app.
type Branding struct {
	Name string `koanf:"name"`
	// AppPrefix is what the Android app's id starts with; the server adds its own UUID. Changing
	// it only counts for a UUID made afterwards.
	AppPrefix string `koanf:"appPrefix"`
}

// Locked marks settings the web app may not change.
type Locked struct{ OIDC, ForwardAuth bool }

// mark notes that key was set outside the database. "enabled: false" alone, as
// in the sample file, leaves the choice to the web app.
func (l *Locked) mark(key string, v any) {
	if strings.HasSuffix(key, ".enabled") && strings.EqualFold(strings.TrimSpace(fmt.Sprint(v)), "false") {
		return
	}
	switch {
	case strings.HasPrefix(key, "auth.oidc."):
		l.OIDC = true
	case strings.HasPrefix(key, "auth.forwardAuth."):
		l.ForwardAuth = true
	}
}

// Storage limits the space collected files may take.
type Storage struct {
	// MaxGB caps screenshots and file transfers together; the oldest go first. 0 is no limit.
	MaxGB int `koanf:"maxGB"`
}

// Transfers limits files sent to or fetched from devices.
type Transfers struct {
	MaxMB int `koanf:"maxMB"`
}

// Maps names the map services. TileURL is used by the browser; SearchURL (a
// Nominatim-style endpoint) by the server, only when someone searches. Empty
// turns address search off.
type Maps struct {
	TileURL   string `koanf:"tileUrl"`
	SearchURL string `koanf:"searchUrl"`
}

// Updates says where newer versions of this server are published.
type Updates struct {
	// ReleasesURL is a release list as GitHub, Gitea and Forgejo serve it. Empty turns updates
	// from the web app off. The root helper reads it from the configuration file as well.
	ReleasesURL string `koanf:"releasesUrl"`
}

// Wake lets the server wake sleeping tablets between check-ins. Check-ins stay the fallback.
type Wake struct {
	// UnifiedPush accepts endpoints from tablets that have a UnifiedPush distributor (e.g. ntfy).
	UnifiedPush bool `koanf:"unifiedPush"`
	FCM         FCM  `koanf:"fcm"`
}

// FCM uses your own Firebase project. It is off until CredentialsFile and the app fields are set.
type FCM struct {
	// CredentialsFile is a Firebase service-account JSON key (Project settings > Service accounts).
	CredentialsFile string `koanf:"credentialsFile"`
	// The Android app's values from google-services.json: project_info.project_id,
	// client.client_info.mobilesdk_app_id, client.api_key.current_key, project_info.project_number.
	ProjectID string `koanf:"projectId"`
	AppID     string `koanf:"appId"`
	APIKey    string `koanf:"apiKey"`
	SenderID  string `koanf:"senderId"`
}

// Enabled reports whether every FCM setting is filled in.
func (f FCM) Enabled() bool {
	return f.CredentialsFile != "" && f.ProjectID != "" && f.AppID != "" && f.APIKey != "" && f.SenderID != ""
}

// Alerts tunes the alerts the server raises about tablets.
type Alerts struct {
	// SilentMinutes is how long a tablet may go without contact before admins are told; 0 turns it off.
	SilentMinutes int `koanf:"silentMinutes"`
}

// TLS modes for Listen.TLS.
const (
	TLSProxy      = "proxy"
	TLSSelfSigned = "self-signed"
	TLSFiles      = "files"
)

type Listen struct {
	Address  string `koanf:"address"`
	TLS      string `koanf:"tls"`
	CertFile string `koanf:"certFile"`
	KeyFile  string `koanf:"keyFile"`
}

type Auth struct {
	Builtin     Builtin     `koanf:"builtin"`
	ForwardAuth ForwardAuth `koanf:"forwardAuth"`
	OIDC        OIDC        `koanf:"oidc"`
}

// Security covers device identity and outbound requests.
type Security struct {
	// AllowUntrustedCerts accepts devices without a certificate from the
	// internal CA, and lets agents accept an untrusted server TLS certificate.
	// Signed responses are still checked. Off by default.
	AllowUntrustedCerts bool `koanf:"allowUntrustedCerts"`
	// AllowPrivateFetch lets outbound requests (OIDC discovery, domain lists,
	// notification targets) reach private and loopback addresses.
	AllowPrivateFetch bool `koanf:"allowPrivateFetch"`
	// LoginMaxFailures is how many failed sign-ins lock an account or address.
	LoginMaxFailures int `koanf:"loginMaxFailures"`
}

type Builtin struct {
	Enabled bool `koanf:"enabled"`
}

type ForwardAuth struct {
	Enabled      bool   `koanf:"enabled"`
	UserHeader   string `koanf:"userHeader"`
	EmailHeader  string `koanf:"emailHeader"`
	GroupsHeader string `koanf:"groupsHeader"`
	NameHeader   string `koanf:"nameHeader"`
	// TrustedProxies may set these headers, besides the server's own trustedProxies.
	TrustedProxies []string `koanf:"trustedProxies"`
}

type OIDC struct {
	Enabled          bool     `koanf:"enabled"`
	Issuer           string   `koanf:"issuer"`
	ClientID         string   `koanf:"clientId"`
	ClientSecret     string   `koanf:"clientSecret"`
	ClientSecretFile string   `koanf:"clientSecretFile"`
	Scopes           []string `koanf:"scopes"`
	GroupsClaim      string   `koanf:"groupsClaim"`
	UsernameClaim    string   `koanf:"usernameClaim"`
	EmailClaim       string   `koanf:"emailClaim"`
	ButtonLabel      string   `koanf:"buttonLabel"`
	// AutoCreateUsers creates an account at first sign-in. New accounts get
	// no permissions until a permission group's IdP claim matches.
	AutoCreateUsers bool `koanf:"autoCreateUsers"`
	// LinkByEmail links a first sign-in to an existing account with the same
	// verified email address.
	LinkByEmail         bool     `koanf:"linkByEmail"`
	AllowedEmailDomains []string `koanf:"allowedEmailDomains"`
	// EndSessionLogout signs the user out of the identity provider too.
	EndSessionLogout bool `koanf:"endSessionLogout"`
	// SecretProblem says why ClientSecretFile could not be read.
	SecretProblem string `koanf:"-"`
}

type Log struct {
	Level  string `koanf:"level"`
	Format string `koanf:"format"`
}

type Metrics struct {
	Enabled bool   `koanf:"enabled"`
	Address string `koanf:"address"`
}

// Defaults returns the built-in default settings.
func Defaults() Config {
	return Config{
		Listen: Listen{Address: ":8080", TLS: TLSProxy},
		Auth: Auth{
			Builtin: Builtin{Enabled: true},
			ForwardAuth: ForwardAuth{
				UserHeader:   "Remote-User",
				EmailHeader:  "Remote-Email",
				GroupsHeader: "Remote-Groups",
				NameHeader:   "Remote-Name",
			},
			OIDC: OIDC{
				Scopes:        []string{"openid", "profile", "email", "groups"},
				GroupsClaim:   "groups",
				UsernameClaim: "preferred_username",
				EmailClaim:    "email",
				ButtonLabel:   "Sign in with single sign-on",
			},
		},
		Security:  Security{LoginMaxFailures: 5},
		Log:       Log{Level: "info", Format: "text"},
		Metrics:   Metrics{Address: ":9090"},
		Alerts:    Alerts{SilentMinutes: 60},
		Wake:      Wake{UnifiedPush: true},
		Storage:   Storage{MaxGB: 20},
		Transfers: Transfers{MaxMB: 500},
		Maps:      Maps{TileURL: "https://tile.openstreetmap.org/{z}/{x}/{y}.png", SearchURL: "https://nominatim.openstreetmap.org/search"},
		Updates:   Updates{ReleasesURL: "https://api.github.com/repos/Cerothen/themis/releases?per_page=30"},
		Branding:  Branding{Name: "Themis", AppPrefix: "app.themis"},
	}
}

// DefaultConfigPaths are tried in order when no --config is given.
var DefaultConfigPaths = []string{"/etc/themis/themis.yaml", "themis.yaml"}

// normalize turns a key path, env var suffix or flag name into a lookup form.
func normalize(s string) string {
	r := strings.NewReplacer(".", "", "_", "", "-", "")
	return strings.ToLower(r.Replace(s))
}

// Keys returns every leaf key path of the defaults, sorted.
func Keys() []string {
	k := koanf.New(".")
	_ = k.Load(structs.Provider(Defaults(), "koanf"), nil)
	keys := k.Keys()
	sort.Strings(keys)
	return dedupe(keys)
}

func dedupe(in []string) []string {
	out := in[:0]
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// FlagName returns the command-line flag name for a key path.
func FlagName(key string) string {
	var b strings.Builder
	for i, r := range key {
		switch {
		case r == '.':
			b.WriteByte('-')
		case r >= 'A' && r <= 'Z':
			if i > 0 && key[i-1] != '.' {
				b.WriteByte('-')
			}
			b.WriteRune(r + ('a' - 'A'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// EnvName returns the environment variable name for a key path.
func EnvName(key string) string {
	return EnvPrefix + strings.ToUpper(strings.ReplaceAll(FlagName(key), "-", "_"))
}

// RegisterFlags adds one string flag per key, plus --config.
// List values are comma-separated.
func RegisterFlags(fs *pflag.FlagSet) {
	fs.String("config", "", "path to the YAML config file")
	for _, key := range Keys() {
		fs.String(FlagName(key), "", "override "+key+" (env "+EnvName(key)+")")
	}
}

// Load builds the configuration. fs may be nil.
func Load(fs *pflag.FlagSet) (Config, string, error) {
	k := koanf.New(".")
	if err := k.Load(structs.Provider(Defaults(), "koanf"), nil); err != nil {
		return Config{}, "", err
	}

	path := ""
	if fs != nil {
		path, _ = fs.GetString("config")
	}
	if path == "" {
		path = os.Getenv(EnvPrefix + "CONFIG")
	}
	if path == "" {
		for _, p := range DefaultConfigPaths {
			if _, err := os.Stat(p); err == nil {
				path = p
				break
			}
		}
	}
	var locked Locked
	if path != "" {
		own := koanf.New(".")
		if err := own.Load(file.Provider(path), yaml.Parser()); err != nil {
			return Config{}, "", fmt.Errorf("read config %s: %w", path, err)
		}
		for key, v := range own.All() {
			locked.mark(key, v)
		}
		if err := k.Merge(own); err != nil {
			return Config{}, "", fmt.Errorf("read config %s: %w", path, err)
		}
	}

	lookup := map[string]string{}
	for _, key := range Keys() {
		lookup[normalize(key)] = key
	}
	listKeys := map[string]bool{}
	for _, key := range Keys() {
		if strings.HasSuffix(key, "trustedProxies") || key == "auth.oidc.scopes" || key == "auth.oidc.allowedEmailDomains" {
			listKeys[key] = true
		}
	}
	set := func(key, raw string) error {
		locked.mark(key, raw)
		if listKeys[key] {
			parts := []string{}
			for _, p := range strings.Split(raw, ",") {
				if p = strings.TrimSpace(p); p != "" {
					parts = append(parts, p)
				}
			}
			return k.Set(key, parts)
		}
		return k.Set(key, raw)
	}

	for _, kv := range os.Environ() {
		name, val, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(name, EnvPrefix) || name == EnvPrefix+"CONFIG" {
			continue
		}
		if key, ok := lookup[normalize(strings.TrimPrefix(name, EnvPrefix))]; ok {
			if err := set(key, val); err != nil {
				return Config{}, "", err
			}
		}
	}

	if fs != nil {
		var err error
		fs.Visit(func(f *pflag.Flag) {
			if f.Name == "config" || err != nil {
				return
			}
			if key, ok := lookup[normalize(f.Name)]; ok {
				err = set(key, f.Value.String())
			}
		})
		if err != nil {
			return Config{}, "", err
		}
	}

	var c Config
	if err := k.UnmarshalWithConf("", &c, koanf.UnmarshalConf{Tag: "koanf", FlatPaths: false}); err != nil {
		return Config{}, "", fmt.Errorf("parse config: %w", err)
	}
	c.Locked = locked
	if err := c.finish(); err != nil {
		return Config{}, "", err
	}
	return c, path, nil
}

func (c *Config) finish() error {
	if c.DataDir == "" {
		return errors.New("dataDir is required (set it in the YAML file, --data-dir or THEMIS_DATA_DIR)")
	}
	abs, err := filepath.Abs(c.DataDir)
	if err != nil {
		return err
	}
	c.DataDir = abs
	switch c.Listen.TLS {
	case TLSProxy, TLSSelfSigned:
	case TLSFiles:
		if c.Listen.CertFile == "" || c.Listen.KeyFile == "" {
			return errors.New("listen.tls is \"files\" but listen.certFile or listen.keyFile is empty")
		}
	default:
		return fmt.Errorf("listen.tls must be proxy, self-signed or files, not %q", c.Listen.TLS)
	}
	if c.Auth.OIDC.ClientSecretFile != "" && c.Auth.OIDC.ClientSecret == "" {
		b, err := os.ReadFile(c.Auth.OIDC.ClientSecretFile)
		if err != nil {
			// Not fatal: devices and built-in accounts must go on working. The sign-in settings show it.
			c.Auth.OIDC.SecretProblem = "clientSecretFile can't be read: " + err.Error()
		}
		c.Auth.OIDC.ClientSecret = strings.TrimSpace(string(b))
	}
	if !c.Auth.Builtin.Enabled && !c.Auth.ForwardAuth.Enabled && !c.Auth.OIDC.Enabled {
		return errors.New("at least one of auth.builtin, auth.forwardAuth or auth.oidc must be enabled")
	}
	return nil
}
