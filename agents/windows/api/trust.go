// Package api talks to the server's device API (docs/spec/api.md). Every answer is checked against
// the certificate authority pinned when the computer was set up, so neither a reverse proxy nor
// somebody on the network can answer in the server's place.
package api

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ErrUntrusted means that something other than this computer's server answered.
var ErrUntrusted = errors.New("the answer is not from this computer's server")

func untrusted(why string) error { return fmt.Errorf("%w: %s", ErrUntrusted, why) }

// SHA256 is the hex fingerprint used for certificates and files.
func SHA256(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Fingerprint reads one as typed: without colons, spaces or case.
func Fingerprint(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'f' {
			return r
		}
		return -1
	}, strings.ToLower(s))
}

// Identity is the certificate at the head of the chain, once valid signatures lead from it to a
// certificate whose fingerprint is pin. The same authority issues the devices' certificates, so one
// with a stated use is refused: the server's own has none, and a stolen device key must not be able
// to answer in the server's place. Dates are not checked: the computer's clock may be wrong.
func Identity(chain [][]byte, pin string) (*x509.Certificate, error) {
	var certs []*x509.Certificate
	for _, der := range chain {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, untrusted("it sent an unreadable certificate")
		}
		certs = append(certs, c)
	}
	if len(certs) == 0 {
		return nil, untrusted("it sent no certificate")
	}
	if len(certs[0].ExtKeyUsage)+len(certs[0].UnknownExtKeyUsage) > 0 {
		return nil, untrusted("it answered with a certificate for something else")
	}
	want, at, left := Fingerprint(pin), certs[0], certs[1:]
	for {
		if SHA256(at.Raw) == want {
			return certs[0], nil
		}
		next := -1
		for i, c := range left {
			// Two candidates can carry the same key; the pinned one goes first.
			if c.IsCA && signedBy(at, c) && (next < 0 || SHA256(c.Raw) == want) {
				next = i
			}
		}
		if next < 0 {
			return nil, untrusted("it is not the one this computer was set up with")
		}
		at = left[next]
		left = append(append([]*x509.Certificate{}, left[:next]...), left[next+1:]...)
	}
}

func signedBy(c, parent *x509.Certificate) bool {
	return parent.CheckSignature(c.SignatureAlgorithm, c.RawTBSCertificate, c.Signature) == nil
}

// Check verifies the signature on one answer.
func Check(id *x509.Certificate, method, path, bodySHA256, nonce, time, signature string) error {
	key, ok := id.PublicKey.(*ecdsa.PublicKey)
	sig, err := base64.StdEncoding.DecodeString(signature)
	sum := sha256.Sum256([]byte(strings.Join([]string{"themis-response-v1", method, path, bodySHA256, nonce, time}, "\n")))
	if !ok || err != nil || !ecdsa.VerifyASN1(key, sum[:], sig) {
		return untrusted("it was not signed by it")
	}
	return nil
}
