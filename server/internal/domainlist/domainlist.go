// Package domainlist downloads self-updating block lists and keeps each
// version as a file named by its hash, one domain per line.
package domainlist

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Limits on one list.
const (
	MaxBytes   = 40 << 20
	MaxDomains = 500_000
)

// Dir is the folder in the data directory that lists are kept in.
const Dir = "lists"

// Parse reads a list in "hosts", "adblock" or "plain" format. Lines it cannot
// use (comments, addresses, rules with paths or exceptions) are skipped.
func Parse(data []byte, format string) ([]string, error) {
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		for _, d := range line(sc.Text(), format) {
			if d = strings.Trim(strings.ToLower(d), "."); valid(d) {
				seen[d] = true
			}
		}
		if len(seen) > MaxDomains {
			return nil, errors.New("the list has more than 500000 domains")
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(seen) == 0 {
		return nil, errors.New("no domains found; check the list's format")
	}
	out := make([]string, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	slices.Sort(out)
	return out, nil
}

func line(s, format string) []string {
	s = strings.TrimSpace(s)
	switch format {
	case "adblock":
		// Only whole-domain blocks: ||example.com^ with no options or path.
		if d, ok := strings.CutPrefix(s, "||"); ok {
			if d, ok = strings.CutSuffix(d, "^"); ok {
				return []string{d}
			}
		}
		return nil
	case "hosts":
		s, _, _ = strings.Cut(s, "#")
		f := strings.Fields(s)
		if len(f) < 2 {
			return nil
		}
		if _, err := netip.ParseAddr(f[0]); err != nil {
			return nil
		}
		return f[1:]
	}
	s, _, _ = strings.Cut(s, "#")
	if f := strings.Fields(s); len(f) == 1 {
		return f
	}
	return nil
}

func valid(d string) bool {
	if len(d) > 253 || !strings.Contains(d, ".") || d == "localhost.localdomain" {
		return false
	}
	if _, err := netip.ParseAddr(d); err == nil {
		return false
	}
	return !strings.ContainsFunc(d, func(r rune) bool { return r <= ' ' || strings.ContainsRune("/\\:*?^|$@!\"'<>()", r) })
}

// IsHash reports whether s names a list file.
func IsHash(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && s == strings.ToLower(s)
}

// Path is where the list with this hash lives.
func Path(dataDir, hash string) string { return filepath.Join(dataDir, Dir, hash) }

// Save writes domains and returns the file's hash.
func Save(dataDir string, domains []string) (string, error) {
	body := []byte(strings.Join(domains, "\n") + "\n")
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	if err := os.MkdirAll(filepath.Join(dataDir, Dir), 0o700); err != nil {
		return "", err
	}
	tmp := Path(dataDir, hash) + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return "", err
	}
	return hash, os.Rename(tmp, Path(dataDir, hash))
}

// Load reads a saved list.
func Load(dataDir, hash string) ([]string, error) {
	b, err := os.ReadFile(Path(dataDir, hash))
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(b)), nil
}

// Prune removes list files whose hash is not in keep.
func Prune(dataDir string, keep map[string]bool) {
	entries, _ := os.ReadDir(filepath.Join(dataDir, Dir))
	for _, e := range entries {
		if IsHash(e.Name()) && !keep[e.Name()] {
			os.Remove(Path(dataDir, e.Name()))
		}
	}
}
