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

	"github.com/Cerothen/themis/server/internal/signing"
)

// Signature algorithms of APK Signature Scheme v2 and v3, both over SHA-256 digests of 1 MB chunks.
const (
	algRSA   uint32 = 0x0103 // PKCS #1 v1.5
	algECDSA uint32 = 0x0201
)

const chunkSize = 1 << 20

// Ids of APK Signature Scheme v3, which adds a signer's earlier keys to its signature.
const (
	attrRotation   uint32 = 0x3ba06f8c // v3: the signer's history
	attrNewerThere uint32 = 0xbeeff00d // v2: a v3 signature exists, so its absence means tampering
	rotationMinSDK        = 28         // Android 9, the first to know v3
	maxSDK                = 0x7fffffff
	// An earlier key vouches for data the old app installed, shared users, permissions and
	// accounts, but can't take the app back (which would be 8). These are Android's defaults.
	formerKeyMay = 1 | 2 | 4 | 16
)

// Sign returns a copy of apk signed by the last of keys. Signatures and stamps the file had are
// dropped. The formats are described at
// https://source.android.com/docs/security/features/apksigning/v2 and .../v3
//
// keys is the signer's history, oldest first and without repetitions, in which every key vouches
// for the next: Android 9 and later accept the app as an update of one signed by any of them.
// Android 8 knows no history and only checks base, the key its devices have known from the start.
// With a single key that is base too, one signature serves every version.
func Sign(apk []byte, base signing.Pair, keys ...signing.Pair) ([]byte, error) {
	if len(keys) == 0 {
		keys = []signing.Pair{base}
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
	sum := digest(apk[:entries], directory, end)

	last := keys[len(keys)-1]
	if len(keys) == 1 && last.Cert.Equal(base.Cert) {
		v2, err := sign(sum, base, nil, nil)
		if err != nil {
			return nil, err
		}
		return assemble(apk[:entries], []pair{{id: v2ID, value: v2}}, directory, end)
	}
	v2, err := sign(sum, base, nil, lp(u32(attrNewerThere), u32(3)))
	if err != nil {
		return nil, err
	}
	history, err := rotation(keys)
	if err != nil {
		return nil, err
	}
	v3, err := sign(sum, last, concat(u32(rotationMinSDK), u32(maxSDK)), lp(u32(attrRotation), history))
	if err != nil {
		return nil, err
	}
	return assemble(apk[:entries], []pair{{id: v2ID, value: v2}, {id: v3ID, value: v3}}, directory, end)
}

// sign makes the block of the one signer. sdks is the range of Android versions a v3 signature is
// for, nil for v2; attrs are its extra attributes, each with its length in front.
func sign(sum []byte, by signing.Pair, sdks, attrs []byte) ([]byte, error) {
	alg, err := algorithm(by)
	if err != nil {
		return nil, err
	}
	signed := concat(
		lp(lp(u32(alg), lp(sum))),
		lp(lp(by.Cert.Raw)),
		sdks,
		lp(attrs),
	)
	sig, err := signature(by, signed)
	if err != nil {
		return nil, err
	}
	spki, err := x509.MarshalPKIXPublicKey(by.Key.Public())
	if err != nil {
		return nil, err
	}
	return lp(lp(lp(signed), sdks, lp(lp(u32(alg), lp(sig))), lp(spki))), nil
}

// rotation is the proof that each key was named by the one before it.
func rotation(keys []signing.Pair) ([]byte, error) {
	out := u32(1)
	var before uint32 // the algorithm the key before signs with
	for i, k := range keys {
		alg, err := algorithm(k)
		if err != nil {
			return nil, err
		}
		signed := concat(lp(k.Cert.Raw), u32(before))
		var sig []byte
		if i > 0 {
			if sig, err = signature(keys[i-1], signed); err != nil {
				return nil, err
			}
		}
		next := alg
		if i == len(keys)-1 {
			next = 0
		}
		out = append(out, lp(lp(signed), u32(formerKeyMay), u32(next), lp(sig))...)
		before = alg
	}
	return out, nil
}

func algorithm(p signing.Pair) (uint32, error) {
	switch p.Key.Public().(type) {
	case *rsa.PublicKey:
		return algRSA, nil
	case *ecdsa.PublicKey:
		return algECDSA, nil
	}
	return 0, errors.New("only RSA and elliptic curve keys can sign an APK")
}

func signature(by signing.Pair, data []byte) ([]byte, error) {
	sum := sha256.Sum256(data)
	return by.Key.Sign(rand.Reader, sum[:], crypto.SHA256)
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
