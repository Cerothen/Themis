// Package signing holds the key that signs every app this server hands out.
//
// The server makes the key itself unless a parent provides one. The key is sealed in
// <dataDir>/signing, so it is part of backups: devices only accept updates signed with the same
// key or one that it vouches for, and losing it means setting them up again. For that the keys used
// before stay there too, sealed the same way.
package signing

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/Cerothen/themis/server/internal/seal"
)

// ErrInvalid wraps problems with a provided key that the person can fix.
var ErrInvalid = errors.New("invalid signing key")

const fileName = "key"

// Info describes the key.
type Info struct {
	Fingerprint string    `json:"fingerprint" doc:"Hex SHA-256 of the certificate, as in 'apksigner verify --print-certs'"`
	Subject     string    `json:"subject"`
	Algorithm   string    `json:"algorithm" doc:"e.g. RSA 3072"`
	Provided    bool      `json:"provided" doc:"A parent provided the key; otherwise the server made it"`
	NotBefore   time.Time `json:"notBefore"`
	NotAfter    time.Time `json:"notAfter"`
}

// Pair is a key with its certificate.
type Pair struct {
	Cert *x509.Certificate
	Key  crypto.Signer
}

// Key signs apps. It is made on first use.
type Key struct {
	dir    string
	name   string
	sealer *seal.Sealer
	now    func() time.Time

	mu       sync.Mutex
	key      crypto.Signer
	cert     *x509.Certificate
	provided bool
	// former are the keys used before, oldest first. The same one can be there more than once.
	former []Pair
}

// stored is what the sealed file holds.
type stored struct {
	Key      []byte       `json:"key"`
	Cert     []byte       `json:"cert"`
	Provided bool         `json:"provided"`
	Former   []storedPair `json:"former,omitempty"`
}

type storedPair struct {
	Key  []byte `json:"key"`
	Cert []byte `json:"cert"`
}

// New opens the key kept in dataDir. name goes into the certificate of a key the server makes.
func New(dataDir, name string, s *seal.Sealer, now func() time.Time) *Key {
	return &Key{dir: filepath.Join(dataDir, "signing"), name: name, sealer: s, now: now}
}

// Get returns the certificate and key, making them the first time.
func (k *Key) Get() (*x509.Certificate, crypto.Signer, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.load(); err != nil {
		return nil, nil, err
	}
	return k.cert, k.key, nil
}

// History is the first key this server ever had, and every key up to the current one, each once.
// A key that came back counts where it was used last, so that the current one always ends the list.
func (k *Key) History() (first Pair, all []Pair, err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.load(); err != nil {
		return Pair{}, nil, err
	}
	used := append(slices.Clone(k.former), Pair{k.cert, k.key})
	for i, p := range used {
		if !slices.ContainsFunc(used[i+1:], func(o Pair) bool { return o.Cert.Equal(p.Cert) }) {
			all = append(all, p)
		}
	}
	return used[0], all, nil
}

// Info describes the current key.
func (k *Key) Info() (*Info, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.load(); err != nil {
		return nil, err
	}
	i := &Info{Fingerprint: Fingerprint(k.cert), Subject: k.cert.Subject.String(), Provided: k.provided, NotBefore: k.cert.NotBefore, NotAfter: k.cert.NotAfter}
	switch p := k.key.Public().(type) {
	case *rsa.PublicKey:
		i.Algorithm = fmt.Sprintf("RSA %d", p.N.BitLen())
	case *ecdsa.PublicKey:
		i.Algorithm = "EC " + p.Curve.Params().Name
	}
	return i, nil
}

// Fingerprint is the hex SHA-256 of a certificate, the way Android tools print it.
func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return hex.EncodeToString(sum[:])
}

// Renew replaces the key with a new one the server makes.
func (k *Key) Renew() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.load(); err != nil {
		return err
	}
	return k.create()
}

// Provide replaces the key with one from a PKCS #12 keystore (.p12, .pfx or a keystore made by
// Android Studio or keytool) or a PEM file with the private key and, optionally, its certificate.
func (k *Key) Provide(file []byte, password string) error {
	key, cert, err := decode(file, password)
	if err != nil {
		return errors.Join(ErrInvalid, err)
	}
	switch p := key.Public().(type) {
	case *rsa.PublicKey:
		if p.N.BitLen() < 2048 {
			return errors.Join(ErrInvalid, errors.New("the RSA key is shorter than 2048 bits"))
		}
	case *ecdsa.PublicKey:
	default:
		return errors.Join(ErrInvalid, errors.New("only RSA and elliptic curve keys can sign apps"))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.load(); err != nil {
		return err
	}
	if cert == nil {
		if cert, err = k.selfSign(key); err != nil {
			return err
		}
	}
	if pub, ok := cert.PublicKey.(interface{ Equal(crypto.PublicKey) bool }); !ok || !pub.Equal(key.Public()) {
		return errors.Join(ErrInvalid, errors.New("the certificate belongs to another key"))
	}
	return k.save(key, cert, true)
}

func decode(file []byte, password string) (crypto.Signer, *x509.Certificate, error) {
	if bytes.HasPrefix(file, []byte{0xfe, 0xed, 0xfe, 0xed}) {
		return nil, nil, errors.New("this is an old Java keystore; convert it with: keytool -importkeystore -srckeystore old.jks -destkeystore new.p12 -deststoretype pkcs12")
	}
	if !bytes.Contains(file, []byte("-----BEGIN ")) {
		key, cert, _, err := pkcs12.DecodeChain(file, password)
		if errors.Is(err, pkcs12.ErrIncorrectPassword) {
			return nil, nil, errors.New("the password is wrong")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("the keystore can't be read: %w", err)
		}
		s, ok := key.(crypto.Signer)
		if !ok {
			return nil, nil, errors.New("the keystore holds no private key")
		}
		return s, cert, nil
	}
	var key crypto.Signer
	var cert *x509.Certificate
	for rest := file; ; {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil {
			break
		}
		switch b.Type {
		case "CERTIFICATE":
			if cert == nil {
				c, err := x509.ParseCertificate(b.Bytes)
				if err != nil {
					return nil, nil, err
				}
				cert = c
			}
		case "PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
			s, err := parseKey(b.Bytes)
			if err != nil {
				return nil, nil, err
			}
			key = s
		case "ENCRYPTED PRIVATE KEY":
			return nil, nil, errors.New("the private key is encrypted; put it into a .p12 file with a password instead")
		}
	}
	if key == nil {
		return nil, nil, errors.New("the file holds no private key")
	}
	return key, cert, nil
}

func parseKey(der []byte) (crypto.Signer, error) {
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if s, ok := k.(crypto.Signer); ok {
			return s, nil
		}
	}
	if k, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return k, nil
	}
	if k, err := x509.ParseECPrivateKey(der); err == nil {
		return k, nil
	}
	return nil, errors.New("the private key can't be read")
}

func (k *Key) path() string { return filepath.Join(k.dir, fileName) }

func (k *Key) load() error {
	if k.key != nil {
		return nil
	}
	sealed, err := os.ReadFile(k.path())
	if errors.Is(err, os.ErrNotExist) {
		return k.create()
	}
	if err != nil {
		return err
	}
	plain, err := k.sealer.Open(sealed)
	if err != nil {
		return fmt.Errorf("%s: %w (is secret.key the one this key was sealed with?)", k.path(), err)
	}
	var st stored
	if err := json.Unmarshal(plain, &st); err != nil {
		return err
	}
	key, err := parseKey(st.Key)
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(st.Cert)
	if err != nil {
		return err
	}
	var former []Pair
	for _, f := range st.Former {
		p := Pair{}
		if p.Key, err = parseKey(f.Key); err != nil {
			return err
		}
		if p.Cert, err = x509.ParseCertificate(f.Cert); err != nil {
			return err
		}
		former = append(former, p)
	}
	k.key, k.cert, k.provided, k.former = key, cert, st.Provided, former
	return nil
}

// create makes a new key. The caller has loaded the one before, if there is any.
func (k *Key) create() error {
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	cert, err := k.selfSign(key)
	if err != nil {
		return err
	}
	return k.save(key, cert, false)
}

// selfSign makes a certificate that outlives the devices: Android doesn't check the dates, and
// an expired one would stop Windows from accepting updates.
func (k *Key) selfSign(key crypto.Signer) (*x509.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	now := k.now()
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: k.name + " apps"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(30, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

// save makes key the current one and keeps the one before.
func (k *Key) save(key crypto.Signer, cert *x509.Certificate, provided bool) error {
	former := k.former
	if k.cert != nil && !k.cert.Equal(cert) {
		former = append(slices.Clone(former), Pair{k.cert, k.key})
	}
	st := stored{Cert: cert.Raw, Provided: provided}
	var err error
	if st.Key, err = x509.MarshalPKCS8PrivateKey(key); err != nil {
		return err
	}
	for _, p := range former {
		der, err := x509.MarshalPKCS8PrivateKey(p.Key)
		if err != nil {
			return err
		}
		st.Former = append(st.Former, storedPair{Key: der, Cert: p.Cert.Raw})
	}
	plain, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(k.dir, 0o700); err != nil {
		return err
	}
	tmp := k.path() + ".new"
	if err := os.WriteFile(tmp, k.sealer.Seal(plain), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, k.path()); err != nil {
		return err
	}
	k.key, k.cert, k.provided, k.former = key, cert, provided, former
	return nil
}
