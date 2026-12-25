package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/pquerna/otp/totp"

	"github.com/Cerothen/themis/server/internal/config"
)

const family = "https://family.example"

func openFamily(t *testing.T) (*App, *client) {
	return openWith(t, func(cfg *config.Config) { cfg.PublicURL = family })
}

type signedIn struct {
	SignedIn   bool
	SecondStep *struct{ Code, Passkey bool }
}

func (c *client) login(password string) signedIn {
	c.t.Helper()
	var r signedIn
	c.do("POST", "/api/v1/auth/login", obj{"username": "parent", "password": password}, 200, &r)
	return r
}

func (c *client) in() bool { code, _ := c.code("GET", "/api/v1/me", nil); return code == 200 }

// withApp switches the authenticator app on and returns its secret and the recovery codes.
func withApp(t *testing.T, c *client) (string, []string) {
	t.Helper()
	c.do("POST", "/api/v1/me/confirm", obj{"password": "correct horse"}, 204, nil)
	var made struct{ Secret, URI string }
	c.do("POST", "/api/v1/me/second-step/totp", nil, 200, &made)
	if !strings.HasPrefix(made.URI, "otpauth://totp/") {
		t.Error(made.URI)
	}
	var codes struct{ RecoveryCodes []string }
	c.do("PUT", "/api/v1/me/second-step/totp", obj{"code": codeAt(t, made.Secret, -30*time.Second)}, 200, &codes)
	if len(codes.RecoveryCodes) != 10 {
		t.Fatalf("recovery codes: %v", codes.RecoveryCodes)
	}
	return made.Secret, codes.RecoveryCodes
}

func codeAt(t *testing.T, secret string, d time.Duration) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now().Add(d))
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestCodesAtSignIn(t *testing.T) {
	a, admin := openFamily(t)
	other := anonymous(admin)
	if r := other.login("correct horse"); !r.SignedIn || r.SecondStep != nil {
		t.Fatalf("signing in without a second step: %+v", r)
	}
	// A browser left open isn't enough to change it.
	admin.refused("an app without the password", "POST", "/api/v1/me/second-step/totp", nil)
	admin.refused("a passkey without the password", "POST", "/api/v1/me/passkeys/start", nil)
	admin.refused("a wrong password", "POST", "/api/v1/me/confirm", obj{"password": "wrong horse"})
	secret, codes := withApp(t, admin)
	if other.in() {
		t.Error("a browser that signed in before is still in")
	}

	thief := anonymous(admin)
	if r := thief.login("correct horse"); r.SignedIn || r.SecondStep == nil || !r.SecondStep.Code || r.SecondStep.Passkey {
		t.Fatalf("the password alone: %+v", r)
	}
	if thief.in() {
		t.Fatal("the password alone signs in")
	}
	for _, x := range [][2]string{{"GET", "/api/v1/children"}, {"GET", "/api/v1/me/second-step"}, {"POST", "/api/v1/me/tokens"}, {"GET", "/api/v1/ws"}} {
		if code, _ := thief.code(x[0], x[1], obj{"name": "x", "permissions": []string{}}); code != 401 {
			t.Errorf("%s with the password alone: %d", x[1], code)
		}
	}
	if code, _ := anonymous(admin).code("POST", "/api/v1/auth/second-step", obj{"code": codeAt(t, secret, 0)}); code != 401 {
		t.Errorf("a code without the password: %d", code)
	}
	second := func(c *client, code string) int {
		n, _ := c.code("POST", "/api/v1/auth/second-step", obj{"code": code})
		return n
	}
	// The code that switched it on was used.
	if n := second(thief, codeAt(t, secret, -30*time.Second)); n != 403 {
		t.Errorf("a used code: %d", n)
	}
	code := codeAt(t, secret, 0)
	if n := second(thief, code[:3]+" "+code[3:]); n != 200 || !thief.in() {
		t.Errorf("a right code: %d", n)
	}
	again := anonymous(admin)
	again.login("correct horse")
	if n := second(again, code); n != 403 || again.in() {
		t.Errorf("the same code again: %d", n)
	}
	if n := second(again, strings.ToLower(codes[0])); n != 200 || !again.in() {
		t.Errorf("a recovery code: %d", n)
	}
	twice := anonymous(admin)
	twice.login("correct horse")
	if n := second(twice, codes[0]); n != 403 {
		t.Errorf("a recovery code twice: %d", n)
	}

	// Guessing, many at once, also by starting over with the password.
	if _, err := a.DB.Exec(`DELETE FROM login_attempt`); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	tried := 0
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			g := anonymous(admin)
			g.login("correct horse")
			for range 5 {
				if second(g, "000000") == 403 {
					mu.Lock()
					tried++
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	if tried > 5 {
		t.Errorf("%d guesses were looked at", tried)
	}

	// Taking it away: with the password only, and by those who may set it.
	if _, err := a.DB.Exec(`DELETE FROM login_attempt`); err != nil {
		t.Fatal(err)
	}
	thief.refused("switching it off without the password", "DELETE", "/api/v1/me/second-step/totp", nil)
	thief.refused("new recovery codes without the password", "POST", "/api/v1/me/second-step/recovery-codes", nil)
	asToken(admin).refused("switching it off with a token", "DELETE", "/api/v1/me/second-step/totp", nil)
	var me obj
	admin.do("GET", "/api/v1/me", nil, 200, &me)
	helper, _ := signInAs(admin, "helper", permGroup(admin, "Helpers", allow("users.manage"), nil, nil))
	helper.refused("taking the administrator's away", "DELETE", "/api/v1/users/"+me["id"].(string)+"/second-step", nil)
	admin.do("DELETE", "/api/v1/me/second-step/totp", nil, 204, nil)
	if r := anonymous(admin).login("correct horse"); !r.SignedIn {
		t.Errorf("after switching it off: %+v", r)
	}
	if n := count(t, a, `SELECT count(*) FROM user_recovery_code`); n != 0 {
		t.Errorf("%d recovery codes stay", n)
	}
}

func TestResetOfSecondStep(t *testing.T) {
	a, admin := openFamily(t)
	withApp(t, admin)
	var me obj
	admin.do("GET", "/api/v1/me", nil, 200, &me)
	var row obj
	admin.do("GET", "/api/v1/users/"+me["id"].(string), nil, 200, &row)
	if row["secondStep"] != true {
		t.Errorf("the list of users: %v", row)
	}
	// Nobody switches it off by saving the user.
	if code, body := admin.edit("user", "/api/v1/users", me["id"].(string), obj{"secondStep": false}); code != 200 {
		t.Fatal(code, body)
	}
	if r := anonymous(admin).login("correct horse"); r.SignedIn {
		t.Error("saving the user switched it off")
	}
	admin.do("DELETE", "/api/v1/users/"+me["id"].(string)+"/second-step", nil, 204, nil)
	if r := anonymous(admin).login("correct horse"); !r.SignedIn {
		t.Error("still on after the reset")
	}
	if n := count(t, a, `SELECT (SELECT count(*) FROM user_totp) + (SELECT count(*) FROM user_recovery_code)`); n != 0 {
		t.Errorf("%d things stay", n)
	}
}

// key is a passkey in software.
type key struct {
	id, user []byte
	priv     *ecdsa.PrivateKey
	count    uint32
	host     string
	origin   string
	flags    byte // user present, verified
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newKey(t *testing.T) *key {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &key{id: id, priv: priv, host: "family.example", origin: family, flags: 0x05}
}

func (k *key) data(extra byte) []byte {
	h := sha256.Sum256([]byte(k.host))
	k.count++
	return binary.BigEndian.AppendUint32(append(h[:], k.flags|extra), k.count)
}

func (k *key) client(kind, challenge string) []byte {
	b, _ := json.Marshal(obj{"type": kind, "challenge": challenge, "origin": k.origin, "crossOrigin": false})
	return b
}

type options struct {
	Options struct {
		Challenge        string
		User             struct{ ID string }
		UserVerification string
	}
}

func (k *key) create(t *testing.T, o options) obj {
	t.Helper()
	pub, err := k.priv.PublicKey.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	p := pub.Bytes()
	cose, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: p[1:33], -3: p[33:]})
	auth := append(k.data(0x40), make([]byte, 16)...)
	auth = append(binary.BigEndian.AppendUint16(auth, uint16(len(k.id))), k.id...)
	att, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": append(auth, cose...)})
	k.user, _ = base64.RawURLEncoding.DecodeString(o.Options.User.ID)
	return obj{"id": b64(k.id), "rawId": b64(k.id), "type": "public-key", "clientExtensionResults": obj{},
		"response": obj{"clientDataJSON": b64(k.client("webauthn.create", o.Options.Challenge)), "attestationObject": b64(att), "transports": []string{"internal"}}}
}

func (k *key) get(t *testing.T, o options) obj {
	t.Helper()
	cd, ad := k.client("webauthn.get", o.Options.Challenge), k.data(0)
	h := sha256.Sum256(cd)
	sum := sha256.Sum256(append(append([]byte{}, ad...), h[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return obj{"id": b64(k.id), "rawId": b64(k.id), "type": "public-key", "clientExtensionResults": obj{},
		"response": obj{"clientDataJSON": b64(cd), "authenticatorData": b64(ad), "signature": b64(sig), "userHandle": b64(k.user)}}
}

func addKey(t *testing.T, c *client) *key {
	t.Helper()
	k := newKey(t)
	c.do("POST", "/api/v1/me/confirm", obj{"password": "correct horse"}, 204, nil)
	var o options
	c.do("POST", "/api/v1/me/passkeys/start", nil, 200, &o)
	c.do("POST", "/api/v1/me/passkeys", obj{"name": "Phone", "answer": k.create(t, o)}, 200, nil)
	return k
}

func TestPasskeys(t *testing.T) {
	_, admin := openFamily(t)
	k := addKey(t, admin)
	c := anonymous(admin)
	ask := func(c *client) options {
		t.Helper()
		var o options
		c.do("POST", "/api/v1/auth/passkey/start", nil, 200, &o)
		if o.Options.UserVerification != "required" {
			t.Errorf("asked for %q", o.Options.UserVerification)
		}
		return o
	}
	try := func(c *client, answer obj) int {
		code, _ := c.code("POST", "/api/v1/auth/passkey", obj{"answer": answer})
		return code
	}
	if n := try(c, k.get(t, ask(c))); n != 200 || !c.in() {
		t.Fatalf("a passkey by itself: %d", n)
	}
	// The password alone doesn't do any more.
	pw := anonymous(admin)
	if r := pw.login("correct horse"); r.SignedIn || !r.SecondStep.Passkey || r.SecondStep.Code || pw.in() {
		t.Errorf("the password with a passkey set up: %+v", r)
	}
	if n := try(pw, k.get(t, ask(pw))); n != 200 || !pw.in() {
		t.Errorf("a passkey after the password: %d", n)
	}

	for what, change := range map[string]func(c *client) obj{
		"another site":              func(c *client) obj { x := *k; x.origin = "https://evil.example"; return x.get(t, ask(c)) },
		"a passkey of another site": func(c *client) obj { x := *k; x.host = "evil.example"; return x.get(t, ask(c)) },
		"nobody unlocked it":        func(c *client) obj { x := *k; x.flags = 0x01; x.count = 1000; return x.get(t, ask(c)) },
		"another key":               func(c *client) obj { x := newKey(t); x.id, x.user = k.id, k.user; return x.get(t, ask(c)) },
		"an unknown key":            func(c *client) obj { x := newKey(t); x.user = k.user; return x.get(t, ask(c)) },
		"an unknown person":         func(c *client) obj { x := *k; x.user = []byte("nobody"); return x.get(t, ask(c)) },
		"an older counter":          func(c *client) obj { x := *k; x.count = 0; return x.get(t, ask(c)) },
		"somebody else's request":   func(c *client) obj { ask(c); return k.get(t, ask(anonymous(admin))) },
		"no request":                func(c *client) obj { return k.get(t, options{}) },
		"an answer from adding":     func(c *client) obj { x := *k; return x.create(t, ask(c)) },
		"nothing":                   func(c *client) obj { ask(c); return obj{} },
	} {
		c := anonymous(admin)
		if n := try(c, change(c)); n != 401 || c.in() {
			t.Errorf("%s: %d", what, n)
		}
	}
	// An answer works once.
	c = anonymous(admin)
	answer := k.get(t, ask(c))
	if n := try(c, answer); n != 200 {
		t.Errorf("a new answer: %d", n)
	}
	if n := try(c, answer); n != 401 {
		t.Errorf("the same answer again: %d", n)
	}

	// Nobody's passkey opens an account that was switched off, and removing it ends it.
	var s struct{ Passkeys []struct{ ID string } }
	admin.do("GET", "/api/v1/me/second-step", nil, 200, &s)
	limited, _ := signInAs(admin, "limited")
	limited.do("POST", "/api/v1/me/confirm", obj{"password": "correct horse"}, 204, nil)
	limited.do("DELETE", "/api/v1/me/passkeys/"+s.Passkeys[0].ID, nil, 204, nil)
	if n := try(c, k.get(t, ask(c))); n != 200 {
		t.Errorf("somebody else removed it: %d", n)
	}
	admin.do("DELETE", "/api/v1/me/passkeys/"+s.Passkeys[0].ID, nil, 204, nil)
	c = anonymous(admin)
	if n := try(c, k.get(t, ask(c))); n != 401 {
		t.Errorf("a passkey that was removed: %d", n)
	}
	if r := anonymous(admin).login("correct horse"); !r.SignedIn {
		t.Error("the second step stays without a way to do it")
	}
}

// Without a domain name there are no passkeys, and the sign-in page knows.
func TestNoPasskeysAtAnAddress(t *testing.T) {
	_, admin := startWithAdmin(t)
	var cfg struct{ PasskeyHost string }
	admin.do("GET", "/api/v1/auth/config", nil, 200, &cfg)
	if cfg.PasskeyHost != "" {
		t.Error(cfg.PasskeyHost)
	}
	if code, _ := admin.code("POST", "/api/v1/auth/passkey/start", nil); code != http.StatusConflict {
		t.Error(code)
	}
}
