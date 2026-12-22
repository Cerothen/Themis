package apkstamp

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"errors"
)

// Signature algorithms of APK Signature Scheme v2, both over SHA-256 digests of 1 MB chunks.
const (
	algRSA   uint32 = 0x0103 // PKCS #1 v1.5
	algECDSA uint32 = 0x0201
)

const chunkSize = 1 << 20

// Sign returns a copy of apk signed with key by APK Signature Scheme v2, which every Android from
// 7.0 on checks. Signatures and stamps the file had are dropped. The format is described at
// https://source.android.com/docs/security/features/apksigning/v2
func Sign(apk []byte, cert *x509.Certificate, key crypto.Signer) ([]byte, error) {
	var alg uint32
	switch key.Public().(type) {
	case *rsa.PublicKey:
		alg = algRSA
	case *ecdsa.PublicKey:
		alg = algECDSA
	default:
		return nil, errors.New("only RSA and elliptic curve keys can sign an APK")
	}
	eocd := findEOCD(apk)
	if eocd < 0 {
		return nil, ErrNoEOCD
	}
	cd := int64(binary.LittleEndian.Uint32(apk[eocd+16:]))
	if cd > eocd {
		return nil, ErrNoEOCD
	}
	// The entries end where an earlier signing block starts.
	entries := cd
	if l, err := parse(apk); err == nil {
		entries = l.blockStart
	}
	directory := apk[cd:eocd]
	// The signature covers the end record as if the directory followed the entries directly.
	end := bytes.Clone(apk[eocd:])
	binary.LittleEndian.PutUint32(end[16:], uint32(entries))

	signed := concat(
		lp(lp(u32(alg), lp(digest(apk[:entries], directory, end)))),
		lp(lp(cert.Raw)),
		lp(),
	)
	sum := sha256.Sum256(signed)
	sig, err := key.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		return nil, err
	}
	spki, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		return nil, err
	}
	signer := lp(lp(signed), lp(lp(u32(alg), lp(sig))), lp(spki))
	return assemble(apk[:entries], []pair{{id: v2ID, value: lp(signer)}}, directory, end)
}

// digest is the v2 content digest: a hash over the hashes of all chunks of the sections.
func digest(sections ...[]byte) []byte {
	var sums []byte
	n := uint32(0)
	for _, s := range sections {
		for len(s) > 0 {
			c := s[:min(len(s), chunkSize)]
			h := sha256.New()
			h.Write([]byte{0xa5})
			h.Write(u32(uint32(len(c))))
			h.Write(c)
			sums = h.Sum(sums)
			s = s[len(c):]
			n++
		}
	}
	top := sha256.Sum256(concat([]byte{0x5a}, u32(n), sums))
	return top[:]
}

func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

func concat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// lp joins parts and puts their length in front.
func lp(parts ...[]byte) []byte {
	b := concat(parts...)
	return append(u32(uint32(len(b))), b...)
}

// assemble puts an APK together: entries, signing block, directory and an end record that points
// at the directory's new place.
func assemble(entries []byte, pairs []pair, directory, end []byte) ([]byte, error) {
	var body []byte
	for _, p := range pairs {
		body = binary.LittleEndian.AppendUint64(body, uint64(len(p.value)+4))
		body = binary.LittleEndian.AppendUint32(body, p.id)
		body = append(body, p.value...)
	}
	size := binary.LittleEndian.AppendUint64(nil, uint64(len(body)+24))
	block := concat(size, body, size, []byte(magic))
	at := int64(len(entries)) + int64(len(block))
	if at > 0xffffffff {
		return nil, errors.New("APK too large for ZIP32")
	}
	end = bytes.Clone(end)
	binary.LittleEndian.PutUint32(end[16:], uint32(at))
	return concat(entries, block, directory, end), nil
}
