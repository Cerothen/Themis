package ca

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Querier is the subset of *sql.DB and *sql.Tx used here.
type Querier interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// Errors returned by device certificate checks.
var (
	ErrInvalid = errors.New("ca: certificate not issued by this server")
	ErrRevoked = errors.New("ca: certificate revoked")
	ErrExpired = errors.New("ca: certificate expired beyond the renewal grace")
	ErrUnknown = errors.New("ca: certificate not on record")
)

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// Issue signs a device certificate for the key in csrDER (a PKCS#10 request
// the device made with its own key) and records it.
func (a *Authority) Issue(ctx context.Context, q Querier, deviceID string, csrDER []byte, now time.Time) (*x509.Certificate, error) {
	csr, err := x509.ParseCertificateRequest(csrDER)
	if err != nil {
		return nil, fmt.Errorf("ca: csr: %w", err)
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("ca: csr signature: %w", err)
	}
	return a.issueFor(ctx, q, deviceID, csr.PublicKey, now)
}

func (a *Authority) issueFor(ctx context.Context, q Querier, deviceID string, pub any, now time.Time) (*x509.Certificate, error) {
	if deviceID == "" {
		return nil, errors.New("ca: empty device id")
	}
	a.mu.RLock()
	parent, key := a.signer()
	a.mu.RUnlock()
	tpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: deviceID, OrganizationalUnit: []string{"device"}},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(DeviceLifetime),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, pub, key)
	if err != nil {
		return nil, err
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO device_cert (serial, device_id, fingerprint, not_before, not_after) VALUES (?, ?, ?, ?, ?)`,
		c.SerialNumber.Text(16), deviceID, Fingerprint(c), ts(c.NotBefore), ts(c.NotAfter))
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Status is the outcome of Verify.
type Status struct {
	DeviceID    string
	Serial      string
	Fingerprint string
	NotAfter    time.Time
	// Renew is set from half-life on; Lapsed when expired but inside the
	// grace (the device may only renew).
	Renew, Lapsed bool
}

// Verify checks a device certificate: issued by the current or previous CA,
// on record, not revoked, and not lapsed beyond the grace.
func (a *Authority) Verify(ctx context.Context, q Querier, der []byte, now time.Time) (Status, error) {
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return Status{}, ErrInvalid
	}
	a.mu.RLock()
	roots := a.roots()
	a.mu.RUnlock()
	// Check the chain at a time inside the certificate's life, so a lapsed
	// certificate can still prove itself for renewal.
	at := now
	if now.After(c.NotAfter) {
		at = c.NotAfter.Add(-time.Minute)
	}
	if _, err := c.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: at, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return Status{}, ErrInvalid
	}
	s := Status{DeviceID: c.Subject.CommonName, Serial: c.SerialNumber.Text(16), Fingerprint: Fingerprint(c), NotAfter: c.NotAfter}
	var revoked sql.NullString
	err = q.QueryRowContext(ctx, `SELECT revoked_at FROM device_cert WHERE serial = ? AND fingerprint = ?`, s.Serial, s.Fingerprint).Scan(&revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrUnknown
	}
	if err != nil {
		return s, err
	}
	if revoked.Valid {
		return s, ErrRevoked
	}
	if now.After(c.NotAfter.Add(LapseGrace)) {
		return s, ErrExpired
	}
	s.Lapsed = now.After(c.NotAfter)
	s.Renew = s.Lapsed || now.After(c.NotBefore.Add(c.NotAfter.Sub(c.NotBefore)/2))
	return s, nil
}

// Renew issues a new certificate for the device that holds oldDER. Revoked
// serials are refused; a lapsed certificate inside the grace may renew.
func (a *Authority) Renew(ctx context.Context, q Querier, oldDER, csrDER []byte, now time.Time) (*x509.Certificate, error) {
	s, err := a.Verify(ctx, q, oldDER, now)
	if err != nil {
		return nil, err
	}
	return a.Issue(ctx, q, s.DeviceID, csrDER, now)
}

// Revoke revokes every live certificate of a device (Offboard, Erase, Reject).
func (a *Authority) Revoke(ctx context.Context, q Querier, deviceID, reason string, now time.Time) error {
	_, err := q.ExecContext(ctx, `UPDATE device_cert SET revoked_at = ?, reason = ? WHERE device_id = ? AND revoked_at IS NULL`, ts(now), reason, deviceID)
	return err
}

// NewChallenge returns 32 random bytes for a device to sign.
func NewChallenge() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}

// VerifyChallenge checks that the holder of cert signed challenge (ASN.1 ECDSA
// over SHA-256), proving it has the key. This is the app-layer check that
// replaces TLS client authentication behind a reverse proxy.
func VerifyChallenge(der, challenge, sig []byte) error {
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return ErrInvalid
	}
	pub, ok := c.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return ErrInvalid
	}
	h := sha256.Sum256(challenge)
	if !ecdsa.VerifyASN1(pub, h[:], sig) {
		return errors.New("ca: challenge signature does not match")
	}
	return nil
}

// VerifyChallengeB64 is VerifyChallenge for a text nonce and a base64 signature.
func VerifyChallengeB64(der []byte, nonce, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return errors.New("ca: signature must be base64")
	}
	return VerifyChallenge(der, []byte(nonce), sig)
}

// ResponseMessage is what the server signs for every response to a device.
func ResponseMessage(method, path string, body []byte, nonce string, at time.Time) []byte {
	return responseMessage(method, path, sha256.Sum256(body), nonce, at)
}

func responseMessage(method, path string, body [sha256.Size]byte, nonce string, at time.Time) []byte {
	return []byte(strings.Join([]string{"themis-response-v1", method, path, hex.EncodeToString(body[:]), nonce, strconv.FormatInt(at.Unix(), 10)}, "\n"))
}

// SignResponse signs a response with the server identity key.
func (a *Authority) SignResponse(method, path string, body []byte, nonce string, at time.Time) ([]byte, error) {
	return a.SignHashed(method, path, sha256.Sum256(body), nonce, at)
}

// SignHashed is SignResponse for a body of which only the SHA-256 is at hand.
func (a *Authority) SignHashed(method, path string, body [sha256.Size]byte, nonce string, at time.Time) ([]byte, error) {
	a.mu.RLock()
	key := a.serverKey
	a.mu.RUnlock()
	h := sha256.Sum256(responseMessage(method, path, body, nonce, at))
	return key.Sign(rand.Reader, h[:], crypto.SHA256)
}

// MaxSkew is how far a signed response's time may differ from the device clock.
const MaxSkew = 5 * time.Minute

// VerifyResponse is the device-side check (reference for the agents): the
// server certificate must chain to the CA the device pinned at enrolment
// (directly, or through the cross-signed certificate after a rotation) and
// the signature must match.
func VerifyResponse(chain [][]byte, pinned *x509.Certificate, method, path string, body []byte, nonce string, at, now time.Time, sig []byte) error {
	if len(chain) < 1 || pinned == nil {
		return ErrInvalid
	}
	leaf, err := x509.ParseCertificate(chain[0])
	if err != nil {
		return ErrInvalid
	}
	if len(leaf.ExtKeyUsage)+len(leaf.UnknownExtKeyUsage) > 0 {
		return ErrInvalid // a device's certificate, or one for TLS: the same authority issues those
	}
	roots, inter := x509.NewCertPool(), x509.NewCertPool()
	roots.AddCert(pinned)
	for _, der := range chain[1:] {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return ErrInvalid
		}
		inter.AddCert(c)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: inter, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	certs := []*x509.Certificate{leaf}
	if d := now.Sub(at); d > MaxSkew || d < -MaxSkew {
		return errors.New("ca: response time outside allowed skew")
	}
	pub, ok := certs[0].PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return ErrInvalid
	}
	h := sha256.Sum256(ResponseMessage(method, path, body, nonce, at))
	if !ecdsa.VerifyASN1(pub, h[:], sig) {
		return errors.New("ca: response signature does not match")
	}
	return nil
}
