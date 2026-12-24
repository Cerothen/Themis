// Package exestamp prepares the Windows program this server hands out: it reads its version, puts
// a server's address and an enrolment ticket into it, and signs it (Authenticode).
//
// The settings sit in a block of their own at the end of the file, before the signature, so the
// signature covers them. The agent reads them in agents/windows/setup.
package exestamp

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"debug/buildinfo"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/sassoftware/relic/v8/lib/authenticode"
	"github.com/sassoftware/relic/v8/lib/certloader"
)

// The block is always this long, so that a new one replaces the last.
const (
	magic     = "THEMIS-SETTINGS1"
	blockSize = 4096
)

// ErrNotAgent means that a file isn't the Windows agent.
var ErrNotAgent = errors.New("this isn't the Windows app: choose its .exe, or the .zip it came in")

// ErrNoVersion means that a Windows program names no version this server can read.
var ErrNoVersion = errors.New("this Windows program has no agent version that this server can read; it is another program, or made for a newer server: update the server first")

// The letter names the component. It isn't checked, because it changed before (d until December 2026).
var versionRe = regexp.MustCompile(`themis-agent-version:([a-z]\d\d\.\d\d\.\d{4,6})[;\x00]`)

// Version reads the version of an agent program.
func Version(exe []byte) (string, error) {
	f, err := pe.NewFile(bytes.NewReader(exe))
	if err != nil {
		return "", ErrNotAgent
	}
	_ = f.Close()
	m := versionRe.FindSubmatch(exe)
	if m == nil {
		return "", ErrNoVersion
	}
	return string(m[1]), nil
}

// Debug reports whether an agent program is a debug build, from the tags that Go notes in it.
func Debug(exe []byte) bool {
	info, err := buildinfo.Read(bytes.NewReader(exe))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(info.Settings, func(s debug.BuildSetting) bool {
		return s.Key == "-tags" && slices.Contains(strings.Split(s.Value, ","), "debug")
	})
}

// directory finds the entry for the signature in the PE header.
func directory(exe []byte) (at int, start, size uint32, err error) {
	bad := errors.New("the program's header is damaged")
	if len(exe) < 0x40 {
		return 0, 0, 0, bad
	}
	h := int(binary.LittleEndian.Uint32(exe[0x3c:])) + 24
	if h < 24 || h+240 > len(exe) {
		return 0, 0, 0, bad
	}
	switch binary.LittleEndian.Uint16(exe[h:]) {
	case 0x10b:
		at = h + 96 + 4*8
	case 0x20b:
		at = h + 112 + 4*8
	default:
		return 0, 0, 0, bad
	}
	return at, binary.LittleEndian.Uint32(exe[at:]), binary.LittleEndian.Uint32(exe[at+4:]), nil
}

// bare is the program without a signature and settings, in a copy.
func bare(exe []byte) ([]byte, error) {
	at, start, size, err := directory(exe)
	if err != nil {
		return nil, err
	}
	end := len(exe)
	if size > 0 {
		if int(start) > end || int(start)+int(size) != end {
			return nil, errors.New("there is data after the signature")
		}
		end = int(start)
	}
	if b := end - blockSize; b > 0 && bytes.HasPrefix(exe[b:end], []byte(magic)) {
		end = b
	}
	out := append(make([]byte, 0, end+blockSize+16<<10), exe[:end]...)
	copy(out[at:at+8], make([]byte, 8))
	return out, nil
}

// Settings are what Sign put into a program, or nil.
func Settings(exe []byte) []byte {
	_, start, size, err := directory(exe)
	if err != nil {
		return nil
	}
	end := len(exe)
	if size > 0 && int(start) <= end {
		end = int(start)
	}
	if b := end - blockSize; b > 0 && bytes.HasPrefix(exe[b:end], []byte(magic)) {
		return bytes.TrimRight(exe[b+len(magic):end], "\x00")
	}
	return nil
}

// Sign signs a program, with settings built in unless they are nil. Any earlier signature and
// settings go.
func Sign(ctx context.Context, exe, settings []byte, cert *x509.Certificate, key crypto.Signer) ([]byte, error) {
	b, err := bare(exe)
	if err != nil {
		return nil, err
	}
	if settings != nil {
		if len(magic)+len(settings) > blockSize {
			return nil, errors.New("the settings are too long")
		}
		b = append(b, make([]byte, (8-len(b)%8)%8)...)
		block := make([]byte, blockSize)
		copy(block[copy(block, magic):], settings)
		b = append(b, block...)
	}
	d, err := authenticode.DigestPE(bytes.NewReader(b), crypto.SHA256, false)
	if err != nil {
		return nil, fmt.Errorf("read the program: %w", err)
	}
	patch, _, err := d.Sign(ctx, &certloader.Certificate{Leaf: cert, Certificates: []*x509.Certificate{cert}, PrivateKey: key}, nil)
	if err != nil {
		return nil, fmt.Errorf("sign the program: %w", err)
	}
	// The library patches files only.
	f, err := os.CreateTemp("", "sign-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		return nil, err
	}
	if err := patch.Apply(f, f.Name()); err != nil {
		return nil, err
	}
	return os.ReadFile(f.Name())
}
