// Package release describes the app release APK the server hands out for enrollment and updates.
package release

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/shogo82148/androidbinary/apk"
)

// Path is the release APK inside the data directory.
const Path = "apk/release.apk"

// MaxSize bounds an uploaded release.
const MaxSize = 200 << 20

// Info is what devices and the console need to know about the release.
type Info struct {
	Package     string `json:"package"`
	VersionCode int64  `json:"versionCode"`
	VersionName string `json:"versionName"`
	SHA256      string `json:"sha256" doc:"Hex SHA-256 of the file"`
	Size        int64  `json:"size"`
	MinSDK      int    `json:"minSdk,omitempty"`
}

// ErrNone means no release APK is present.
var ErrNone = errors.New("no release APK")

// Store reads and replaces the release APK, caching its parsed info by modification time.
type Store struct {
	DataDir string

	mu     sync.Mutex
	cached *Info
	mtime  time.Time
}

func (s *Store) File() string { return filepath.Join(s.DataDir, Path) }

// Info returns the current release's metadata, or ErrNone.
func (s *Store) Info() (*Info, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fi, err := os.Stat(s.File())
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNone
	}
	if err != nil {
		return nil, err
	}
	if s.cached != nil && fi.ModTime().Equal(s.mtime) && fi.Size() == s.cached.Size {
		return s.cached, nil
	}
	info, err := Inspect(s.File())
	if err != nil {
		return nil, err
	}
	s.cached, s.mtime = info, fi.ModTime()
	return info, nil
}

// Inspect reads an APK's package, version and checksum.
func Inspect(path string) (*Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	pkg, err := apk.OpenZipReader(f, fi.Size())
	if err != nil {
		return nil, fmt.Errorf("not an APK: %w", err)
	}
	defer pkg.Close()
	m := pkg.Manifest()
	code, err := m.VersionCode.Int32()
	if err != nil {
		return nil, fmt.Errorf("APK has no versionCode: %w", err)
	}
	name, _ := m.VersionName.String()
	minSDK, _ := m.SDK.Min.Int32()
	h := sha256.New()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return &Info{Package: pkg.PackageName(), VersionCode: int64(code), VersionName: name,
		SHA256: hex.EncodeToString(h.Sum(nil)), Size: fi.Size(), MinSDK: int(minSDK)}, nil
}

// Replace installs a new release from tmp (a file in the same data directory), after checks.
// A different package ID than the current release is refused: tablets could not update to it
// and Device Owner would have to be removed first.
func (s *Store) Replace(tmp string) (*Info, error) {
	next, err := Inspect(tmp)
	if err != nil {
		return nil, err
	}
	if cur, err := s.Info(); err == nil && cur.Package != next.Package {
		return nil, fmt.Errorf("package %s does not match the current release (%s)", next.Package, cur.Package)
	}
	if err := os.Rename(tmp, s.File()); err != nil {
		return nil, err
	}
	return s.Info()
}
