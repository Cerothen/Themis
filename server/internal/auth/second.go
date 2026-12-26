package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/Cerothen/themis/server/internal/ids"
)

// People with a password can add a second step: codes from an authenticator app, and passkeys.
// A passkey also signs in by itself, because it is two things already: the device that holds it,
// and the finger, face or PIN that opens it. Whoever comes through an identity provider has
// theirs there.

// Errors of the second step.
var (
	ErrNoPending   = errors.New("auth: the first step is too long ago")
	ErrBadCode     = errors.New("auth: wrong code")
	ErrUnconfirmed = errors.New("auth: confirm the password first")
	ErrNoPasskeys  = errors.New("auth: passkeys need HTTPS and a domain name")
	ErrNoPassword  = errors.New("auth: this account has no password")
	ErrPasskey     = errors.New("auth: the passkey was not accepted")
)

const (
	pendingFor  = 10 * time.Minute // from the password to the second step
	confirmFor  = 10 * time.Minute // from the password to changing the second step
	recoverySet = 10

	sessPending   = "pendingUser"
	sessPendingAt = "pendingUntil"
	sessConfirmed = "confirmedUntil"
	sessNewTOTP   = "newTotp"
	sessCeremony  = "passkey"
)

// SecondStep is how a person's second step is set up.
type SecondStep struct {
	Available     bool      `json:"available" doc:"The account has a password, so it can have a second step"`
	Confirmed     bool      `json:"confirmed" doc:"The password was given a moment ago, so changes are allowed"`
	On            bool      `json:"on"`
	TOTP          bool      `json:"totp"`
	Passkeys      []Passkey `json:"passkeys"`
	RecoveryCodes int       `json:"recoveryCodes" doc:"How many are left"`
}

// Passkey is one of a person's passkeys.
type Passkey struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Host       string  `json:"host" doc:"The web address it works at"`
	CreatedAt  string  `json:"createdAt"`
	LastUsedAt *string `json:"lastUsedAt,omitempty"`
}

// brief lets a session that nobody signed in with end soon, so that strangers can't fill the
// database with them.
func (s *Service) brief(ctx context.Context) {
	if s.Sessions.GetString(ctx, sessUser) == "" {
		s.Sessions.SetDeadline(ctx, time.Now().Add(pendingFor))
	}
}

func (s *Service) hasPassword(ctx context.Context, userID string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM user_identity WHERE user_id = ? AND provider = 'builtin'`, userID).Scan(&n)
	return n > 0 && s.Cfg.Auth.Builtin.Enabled, err
}

// SecondStepOf tells how a person's second step is set up.
func (s *Service) SecondStepOf(ctx context.Context, userID string) (SecondStep, error) {
	out := SecondStep{Passkeys: []Passkey{}, Confirmed: s.confirmed(ctx) == nil}
	var err error
	if out.Available, err = s.hasPassword(ctx, userID); err != nil {
		return out, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT second_step, EXISTS (SELECT 1 FROM user_totp WHERE user_id = user.id),
		(SELECT count(*) FROM user_recovery_code WHERE user_id = user.id AND used_at IS NULL) FROM user WHERE id = ?`, userID).
		Scan(&out.On, &out.TOTP, &out.RecoveryCodes); err != nil {
		return out, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, host, created_at, last_used_at FROM user_passkey WHERE user_id = ? ORDER BY created_at`, userID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k Passkey
		if err := rows.Scan(&k.ID, &k.Name, &k.Host, &k.CreatedAt, &k.LastUsedAt); err != nil {
			return out, err
		}
		out.Passkeys = append(out.Passkeys, k)
	}
	return out, rows.Err()
}

// AwaitSecond remembers in the session that the password was right. Nobody is signed in by it.
func (s *Service) AwaitSecond(ctx context.Context, userID string) error {
	if err := s.Sessions.RenewToken(ctx); err != nil {
		return err
	}
	s.Sessions.Put(ctx, sessPending, userID)
	s.Sessions.Put(ctx, sessPendingAt, s.Now().Add(pendingFor).Unix())
	s.brief(ctx)
	return nil
}

// FinishSecond takes a code from the authenticator app or a recovery code after the password,
// and signs the person in.
func (s *Service) FinishSecond(r *http.Request, code string) (*Principal, error) {
	ctx := r.Context()
	uid := s.Sessions.GetString(ctx, sessPending)
	if uid == "" || s.Now().Unix() > s.Sessions.GetInt64(ctx, sessPendingAt) {
		return nil, ErrNoPending
	}
	keys := []string{"second:" + uid}
	if err := s.attempt(ctx, keys); err != nil {
		return nil, err
	}
	ok, err := s.checkCode(ctx, uid, code)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrBadCode
	}
	if err := s.succeeded(ctx, keys); err != nil {
		return nil, err
	}
	return s.signInBuiltin(r, uid)
}

func (s *Service) signInBuiltin(r *http.Request, userID string) (*Principal, error) {
	p, err := s.Load(r.Context(), userID)
	if err != nil {
		return nil, err
	}
	if err := s.StartSession(r, userID, "builtin"); err != nil {
		return nil, err
	}
	p.Provider = "builtin"
	return p, nil
}

// checkCode uses a code up: each works once.
func (s *Service) checkCode(ctx context.Context, userID, code string) (bool, error) {
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
	if len(code) != otp.DigitsSix.Length() {
		return s.changed(s.DB.ExecContext(ctx, `UPDATE user_recovery_code SET used_at = ? WHERE user_id = ? AND code_hash = ? AND used_at IS NULL`, ts(s.Now()), userID, hash(code)))
	}
	var sealed []byte
	err := s.DB.QueryRowContext(ctx, `SELECT secret FROM user_totp WHERE user_id = ?`, userID).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	secret, err := s.Sealer.Open(sealed)
	if err != nil {
		return false, err
	}
	step, ok := matchTOTP(string(secret), code, s.Now())
	if !ok {
		return false, nil
	}
	return s.changed(s.DB.ExecContext(ctx, `UPDATE user_totp SET last_step = ? WHERE user_id = ? AND last_step < ?`, step, userID, step))
}

func (s *Service) changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

const totpPeriod = 30

// matchTOTP finds the time step that a code belongs to: now, or one before or after for clocks
// that are a little off.
func matchTOTP(secret, code string, now time.Time) (int64, bool) {
	for _, d := range []int64{0, -1, 1} {
		step := now.Unix()/totpPeriod + d
		want, err := totp.GenerateCode(secret, time.Unix(step*totpPeriod, 0))
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// Confirm checks the password again before the second step can be changed, so that a browser
// somebody left open isn't enough.
func (s *Service) Confirm(ctx context.Context, p *Principal, password, addr string) error {
	if ok, err := s.hasPassword(ctx, p.UserID); err != nil || !ok {
		return errors.Join(err, ErrNoPassword)
	}
	who, err := s.LoginBuiltin(ctx, p.Username, password, addr)
	if err != nil {
		return err
	}
	if who.UserID != p.UserID {
		return ErrBadLogin
	}
	s.Sessions.Put(ctx, sessConfirmed, s.Now().Add(confirmFor).Unix())
	return nil
}

// Ways for a person to prove again who they are.
const (
	ByPassword = "password"
	ByOIDC     = "oidc"
	ByNothing  = "none" // whoever vouches for them, such as a proxy, can't be asked again
)

// HowToConfirm is how p can prove who they are again.
func (s *Service) HowToConfirm(ctx context.Context, p *Principal) (string, error) {
	switch p.Provider {
	case "oidc":
		return ByOIDC, nil
	case "builtin":
		if ok, err := s.hasPassword(ctx, p.UserID); err != nil || ok {
			return ByPassword, err
		}
	}
	return ByNothing, nil
}

// Confirmed reports whether p proved a moment ago who they are, as far as they can.
func (s *Service) Confirmed(ctx context.Context, p *Principal) error {
	how, err := s.HowToConfirm(ctx, p)
	if err != nil || how == ByNothing {
		return err
	}
	return s.confirmed(ctx)
}

func (s *Service) confirmed(ctx context.Context) error {
	if s.Now().Unix() > s.Sessions.GetInt64(ctx, sessConfirmed) {
		return ErrUnconfirmed
	}
	return nil
}

// NewTOTP makes the secret for an authenticator app. It counts once SaveTOTP saw a code.
func (s *Service) NewTOTP(ctx context.Context, p *Principal, issuer string) (secret, uri string, err error) {
	if err := s.confirmed(ctx); err != nil {
		return "", "", err
	}
	// The colon separates issuer and account in the address.
	k, err := totp.Generate(totp.GenerateOpts{Issuer: strings.ReplaceAll(issuer, ":", " "), AccountName: strings.ReplaceAll(p.Username, ":", " "), Period: totpPeriod})
	if err != nil {
		return "", "", err
	}
	s.Sessions.Put(ctx, sessNewTOTP, k.Secret())
	return k.Secret(), k.URL(), nil
}

// SaveTOTP switches codes on after the app showed a right one. The recovery codes it returns are
// new and only there when this is the first second step.
func (s *Service) SaveTOTP(ctx context.Context, p *Principal, code string) ([]string, error) {
	if err := s.confirmed(ctx); err != nil {
		return nil, err
	}
	secret := s.Sessions.GetString(ctx, sessNewTOTP)
	step, ok := matchTOTP(secret, strings.ReplaceAll(code, " ", ""), s.Now())
	if secret == "" || !ok {
		return nil, ErrBadCode
	}
	codes, err := s.addMethod(ctx, p, `INSERT INTO user_totp (user_id, secret, last_step) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET secret = excluded.secret, last_step = excluded.last_step`, p.UserID, s.Sealer.Seal([]byte(secret)), step)
	if err == nil {
		s.Sessions.Remove(ctx, sessNewTOTP)
	}
	return codes, err
}

// addMethod saves a way to do the second step. The first one brings recovery codes and signs the
// person's other browsers out.
func (s *Service) addMethod(ctx context.Context, p *Principal, query string, args ...any) ([]string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return nil, err
	}
	var on bool
	if err := tx.QueryRowContext(ctx, `SELECT second_step FROM user WHERE id = ?`, p.UserID).Scan(&on); err != nil {
		return nil, err
	}
	if on {
		return []string{}, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE user SET second_step = 1 WHERE id = ?`, p.UserID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_session WHERE user_id = ? AND id <> ?`, p.UserID, p.SessionID); err != nil {
		return nil, err
	}
	codes, err := recoveryCodes(ctx, tx, p.UserID)
	if err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

func recoveryCodes(ctx context.Context, tx *sql.Tx, userID string) ([]string, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_recovery_code WHERE user_id = ?`, userID); err != nil {
		return nil, err
	}
	codes := make([]string, recoverySet)
	for i := range codes {
		// 60 random bits: enough that a plain hash can't be reversed.
		c := rand.Text()[:12]
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_recovery_code (user_id, code_hash) VALUES (?, ?)`, userID, hash(c)); err != nil {
			return nil, err
		}
		codes[i] = c[:4] + "-" + c[4:8] + "-" + c[8:]
	}
	return codes, nil
}

// NewRecoveryCodes replaces the recovery codes.
func (s *Service) NewRecoveryCodes(ctx context.Context, p *Principal) ([]string, error) {
	if err := s.confirmed(ctx); err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var on bool
	if err := tx.QueryRowContext(ctx, `SELECT second_step FROM user WHERE id = ?`, p.UserID).Scan(&on); err != nil {
		return nil, err
	}
	if !on {
		return []string{}, nil
	}
	codes, err := recoveryCodes(ctx, tx, p.UserID)
	if err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

// RemoveTOTP switches codes off.
func (s *Service) RemoveTOTP(ctx context.Context, p *Principal) error {
	return s.removeMethod(ctx, p, `DELETE FROM user_totp WHERE user_id = ?`, p.UserID)
}

// RemovePasskey forgets one of the person's passkeys.
func (s *Service) RemovePasskey(ctx context.Context, p *Principal, id string) error {
	return s.removeMethod(ctx, p, `DELETE FROM user_passkey WHERE user_id = ? AND id = ?`, p.UserID, id)
}

func (s *Service) removeMethod(ctx context.Context, p *Principal, query string, args ...any) error {
	if err := s.confirmed(ctx); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	const left = `(EXISTS (SELECT 1 FROM user_totp WHERE user_id = ?1) OR EXISTS (SELECT 1 FROM user_passkey WHERE user_id = ?1))`
	if _, err := tx.ExecContext(ctx, `UPDATE user SET second_step = `+left+` WHERE id = ?1`, p.UserID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_recovery_code WHERE user_id = ?1 AND NOT `+left, p.UserID); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetSecondStep takes a person's whole second step away, for somebody who lost it.
func (s *Service) ResetSecondStep(ctx context.Context, userID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM user_totp WHERE user_id = ?`, `DELETE FROM user_passkey WHERE user_id = ?`, `DELETE FROM user_recovery_code WHERE user_id = ?`,
		`UPDATE user SET second_step = 0 WHERE id = ?`} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PasskeyHost is the host name that passkeys belong to: that of publicUrl, or the address the
// browser used. It is empty where browsers don't offer them, which is without HTTPS (other than
// on localhost) and at a bare IP address.
func (s *Service) PasskeyHost(r *http.Request) string {
	u, err := url.Parse(Origin(s.Cfg.PublicURL, r))
	if err != nil || !s.Cfg.Auth.Builtin.Enabled {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if _, err := netip.ParseAddr(host); err == nil || (u.Scheme != "https" && host != "localhost") {
		return ""
	}
	return host
}

func (s *Service) relyingParty(r *http.Request, name string) (*webauthn.WebAuthn, error) {
	host := s.PasskeyHost(r)
	if host == "" {
		return nil, ErrNoPasskeys
	}
	limit := webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute, TimeoutUVD: 5 * time.Minute}
	return webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: name, RPOrigins: []string{Origin(s.Cfg.PublicURL, r)},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: limit, Registration: limit},
	})
}

// keyOwner is a person as the passkey library sees them.
type keyOwner struct {
	p    *Principal
	keys []webauthn.Credential
}

func (o *keyOwner) WebAuthnID() []byte                         { return []byte(o.p.UserID) }
func (o *keyOwner) WebAuthnName() string                       { return o.p.Username }
func (o *keyOwner) WebAuthnDisplayName() string                { return firstNonEmpty(o.p.Name, o.p.Username) }
func (o *keyOwner) WebAuthnCredentials() []webauthn.Credential { return o.keys }

func (s *Service) keyOwner(ctx context.Context, p *Principal, host string) (*keyOwner, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT credential FROM user_passkey WHERE user_id = ? AND host = ?`, p.UserID, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	o := &keyOwner{p: p}
	for rows.Next() {
		var text string
		var c webauthn.Credential
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(text), &c); err != nil {
			return nil, err
		}
		o.keys = append(o.keys, c)
	}
	return o, rows.Err()
}

func (s *Service) putCeremony(ctx context.Context, what string, d *webauthn.SessionData) error {
	b, err := json.Marshal(d)
	s.Sessions.Put(ctx, sessCeremony, what+string(b))
	return err
}

// takeCeremony returns the challenge that was given out for what, once.
func (s *Service) takeCeremony(ctx context.Context, what string) (webauthn.SessionData, error) {
	var d webauthn.SessionData
	text, ok := strings.CutPrefix(s.Sessions.PopString(ctx, sessCeremony), what)
	if !ok || json.Unmarshal([]byte(text), &d) != nil {
		return d, ErrPasskey
	}
	return d, nil
}

const (
	ceremonyAdd    = "add:"
	ceremonySignIn = "signin:"
)

// NewPasskey returns what the browser needs to make a passkey.
func (s *Service) NewPasskey(r *http.Request, p *Principal, name string) (*protocol.CredentialCreation, error) {
	ctx := r.Context()
	if err := s.confirmed(ctx); err != nil {
		return nil, err
	}
	w, err := s.relyingParty(r, name)
	if err != nil {
		return nil, err
	}
	o, err := s.keyOwner(ctx, p, w.Config.RPID)
	if err != nil {
		return nil, err
	}
	have := make([]protocol.CredentialDescriptor, len(o.keys))
	for i := range o.keys {
		have[i] = o.keys[i].Descriptor()
	}
	opts, d, err := w.BeginRegistration(o, webauthn.WithExclusions(have))
	if err != nil {
		return nil, err
	}
	return opts, s.putCeremony(ctx, ceremonyAdd, d)
}

// SavePasskey keeps the passkey that the browser made.
func (s *Service) SavePasskey(r *http.Request, p *Principal, name string, answer []byte) ([]string, error) {
	ctx := r.Context()
	if err := s.confirmed(ctx); err != nil {
		return nil, err
	}
	d, err := s.takeCeremony(ctx, ceremonyAdd)
	if err != nil {
		return nil, err
	}
	w, err := s.relyingParty(r, "")
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return nil, errors.Join(ErrPasskey, err)
	}
	c, err := w.CreateCredential(&keyOwner{p: p}, d, parsed)
	if err != nil {
		return nil, errors.Join(ErrPasskey, err)
	}
	text, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return s.addMethod(ctx, p, `INSERT INTO user_passkey (id, user_id, name, host, credential_id, credential) VALUES (?, ?, ?, ?, ?, ?)`,
		ids.New(), p.UserID, name, w.Config.RPID, c.ID, string(text))
}

// AskPasskey returns what the browser needs to sign in with a passkey, whoever's it is.
func (s *Service) AskPasskey(r *http.Request) (*protocol.CredentialAssertion, error) {
	w, err := s.relyingParty(r, "")
	if err != nil {
		return nil, err
	}
	opts, d, err := w.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	s.brief(r.Context())
	return opts, s.putCeremony(r.Context(), ceremonySignIn, d)
}

// SignInPasskey signs in the owner of a passkey.
func (s *Service) SignInPasskey(r *http.Request, answer []byte) (*Principal, error) {
	ctx := r.Context()
	d, err := s.takeCeremony(ctx, ceremonySignIn)
	if err != nil {
		return nil, err
	}
	w, err := s.relyingParty(r, "")
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return nil, errors.Join(ErrPasskey, err)
	}
	owner := func(_, userID []byte) (webauthn.User, error) {
		p, err := s.Load(ctx, string(userID))
		if err != nil {
			return nil, err
		}
		if ok, err := s.hasPassword(ctx, p.UserID); err != nil || !ok {
			return nil, errors.Join(ErrNoPassword, err)
		}
		return s.keyOwner(ctx, p, w.Config.RPID)
	}
	u, c, err := w.ValidatePasskeyLogin(owner, d, parsed)
	if err != nil {
		return nil, errors.Join(ErrPasskey, err)
	}
	if c.Authenticator.CloneWarning {
		return nil, errors.Join(ErrPasskey, errors.New("its counter went backwards, so there may be a copy of it"))
	}
	text, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE user_passkey SET credential = ?, last_used_at = ? WHERE credential_id = ?`, string(text), ts(s.Now()), c.ID); err != nil {
		return nil, err
	}
	return s.signInBuiltin(r, string(u.WebAuthnID()))
}
