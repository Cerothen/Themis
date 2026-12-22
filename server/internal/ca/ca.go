// Package ca is the server's own certificate authority. It issues device
// client certificates (1 year, renewed at half-life), a server identity
// certificate whose key signs every response to devices, and handles
// revocation, rotation and reconnect requests. Identity is checked in the
// application layer, so it works behind a TLS-terminating reverse proxy.
package ca

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Cerothen/themis/server/internal/seal"
)

// Lifetimes.
const (
	CALifetime     = 20 * 365 * 24 * time.Hour
	DeviceLifetime = 365 * 24 * time.Hour
	ServerLifetime = 365 * 24 * time.Hour
	LapseGrace     = 365 * 24 * time.Hour // a lapsed device certificate may still renew this long
	RotateBefore   = 2 * 365 * 24 * time.Hour
)

// Dir is the folder inside the data directory.
const Dir = "ca"

// Authority holds the CA and the server identity.
type Authority struct {
	mu        sync.RWMutex
	dir       string
	sealer    *seal.Sealer
	cert      *x509.Certificate // current CA
	key       *ecdsa.PrivateKey
	previous  *x509.Certificate // trusted during a rotation overlap
	cross     *x509.Certificate // current CA public key signed by the previous CA
	server    *x509.Certificate
	serverKey *ecdsa.PrivateKey
	name      string
}

// Fingerprint is the SHA-256 of a certificate's DER, hex encoded (pinned by devices).
func Fingerprint(c *x509.Certificate) string {
	s := sha256.Sum256(c.Raw)
	return hex.EncodeToString(s[:])
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n.Add(n, big.NewInt(1))
}

func newKey() *ecdsa.PrivateKey {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return k
}

// LoadOrCreate opens <dataDir>/ca, creating the CA and server identity on first start.
func LoadOrCreate(dataDir, name string, s *seal.Sealer, now time.Time) (*Authority, error) {
	a := &Authority{dir: filepath.Join(dataDir, Dir), sealer: s, name: name}
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return nil, err
	}
	if _, err := os.Stat(a.path("ca.crt")); errors.Is(err, os.ErrNotExist) {
		if err := a.create(now); err != nil {
			return nil, err
		}
		return a, nil
	}
	return a, a.load(now)
}

func (a *Authority) path(n string) string { return filepath.Join(a.dir, n) }

func (a *Authority) create(now time.Time) error {
	a.key = newKey()
	c, err := a.selfSign(a.key, now)
	if err != nil {
		return err
	}
	a.cert = c
	if err := a.issueServer(now); err != nil {
		return err
	}
	return a.save()
}

func (a *Authority) selfSign(k *ecdsa.PrivateKey, now time.Time) (*x509.Certificate, error) {
	tpl := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: a.name + " device CA " + now.UTC().Format("2006-01-02")},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(CALifetime),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true, IsCA: true, MaxPathLen: 1,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

func (a *Authority) issueServer(now time.Time) error {
	a.serverKey = newKey()
	tpl := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: a.name + " server identity"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(ServerLifetime),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, a.cert, &a.serverKey.PublicKey, a.key)
	if err != nil {
		return err
	}
	a.server, err = x509.ParseCertificate(der)
	return err
}

func writePEM(path, typ string, der []byte) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600)
}

func readCert(path string) (*x509.Certificate, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, fmt.Errorf("%s: no PEM", path)
	}
	return x509.ParseCertificate(blk.Bytes)
}

func (a *Authority) writeKey(path string, k *ecdsa.PrivateKey) error {
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return err
	}
	return os.WriteFile(path, a.sealer.Seal(der), 0o600)
}

func (a *Authority) readKey(path string) (*ecdsa.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	der, err := a.sealer.Open(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w (is secret.key the one this CA was made with?)", path, err)
	}
	return x509.ParseECPrivateKey(der)
}

func (a *Authority) save() error {
	if err := writePEM(a.path("ca.crt"), "CERTIFICATE", a.cert.Raw); err != nil {
		return err
	}
	if err := a.writeKey(a.path("ca.key"), a.key); err != nil {
		return err
	}
	if err := writePEM(a.path("server.crt"), "CERTIFICATE", a.server.Raw); err != nil {
		return err
	}
	if err := a.writeKey(a.path("server.key"), a.serverKey); err != nil {
		return err
	}
	for name, c := range map[string]*x509.Certificate{"previous.crt": a.previous, "cross.crt": a.cross} {
		if c == nil {
			os.Remove(a.path(name))
		} else if err := writePEM(a.path(name), "CERTIFICATE", c.Raw); err != nil {
			return err
		}
	}
	return nil
}

func (a *Authority) load(now time.Time) error {
	var err error
	if a.cert, err = readCert(a.path("ca.crt")); err != nil {
		return err
	}
	if a.key, err = a.readKey(a.path("ca.key")); err != nil {
		return err
	}
	if a.server, err = readCert(a.path("server.crt")); err != nil {
		return err
	}
	if a.serverKey, err = a.readKey(a.path("server.key")); err != nil {
		return err
	}
	if c, err := readCert(a.path("previous.crt")); err == nil && now.Before(c.NotAfter) {
		a.previous = c
	}
	if c, err := readCert(a.path("cross.crt")); err == nil {
		a.cross = c
	}
	// The server identity renews itself at half-life.
	if now.After(a.server.NotBefore.Add(a.server.NotAfter.Sub(a.server.NotBefore) / 2)) {
		if err := a.issueServer(now); err != nil {
			return err
		}
		return a.save()
	}
	return nil
}

// Rotate makes a new CA. The old one stays trusted until its certificates
// expire; devices learn the new one from a certificate cross-signed by the old.
func (a *Authority) Rotate(now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	oldCert, oldKey := a.cert, a.key
	key := newKey()
	c, err := a.selfSign(key, now)
	if err != nil {
		return err
	}
	cross := *c
	cross.SerialNumber = serial()
	der, err := x509.CreateCertificate(rand.Reader, &cross, oldCert, &key.PublicKey, oldKey)
	if err != nil {
		return err
	}
	if a.cross, err = x509.ParseCertificate(der); err != nil {
		return err
	}
	a.previous, a.cert, a.key = oldCert, c, key
	if err := a.issueServer(now); err != nil {
		return err
	}
	return a.save()
}

// Info describes the CA for Settings > Server > Certificate authority.
type Info struct {
	Name         string    `json:"name"`
	Fingerprint  string    `json:"fingerprint"`
	NotBefore    time.Time `json:"notBefore"`
	NotAfter     time.Time `json:"notAfter"`
	NextRotation time.Time `json:"nextRotation"`
	Previous     string    `json:"previousFingerprint,omitempty"`
}

// Info returns the current CA's details.
func (a *Authority) Info() Info {
	a.mu.RLock()
	defer a.mu.RUnlock()
	i := Info{Name: a.cert.Subject.CommonName, Fingerprint: Fingerprint(a.cert), NotBefore: a.cert.NotBefore, NotAfter: a.cert.NotAfter,
		NextRotation: a.cert.NotAfter.Add(-RotateBefore)}
	if a.previous != nil {
		i.Previous = Fingerprint(a.previous)
	}
	return i
}

// CACertPEM is the current CA certificate (Download CA certificate), followed
// by the cross-signed certificate during a rotation.
func (a *Authority) CACertPEM() []byte {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a.cert.Raw})
	if a.cross != nil {
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a.cross.Raw})...)
	}
	return out
}

// ServerChain is the server identity certificate and the CA (plus the
// cross-signed certificate) that devices verify signatures with.
func (a *Authority) ServerChain() [][]byte {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := [][]byte{a.server.Raw, a.cert.Raw}
	if a.cross != nil {
		out = append(out, a.cross.Raw)
	}
	return out
}

func (a *Authority) roots() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(a.cert)
	if a.previous != nil {
		p.AddCert(a.previous)
	}
	return p
}

// signer is the key that signs device certificates.
func (a *Authority) signer() (*x509.Certificate, crypto.Signer) { return a.cert, a.key }
