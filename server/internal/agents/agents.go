// Package agents stores the agent packages (the Android APK and later other
// platforms' installers) and serves the default one for each OS at /app.
package agents

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Cerothen/themis/server/internal/apkstamp"
	"github.com/Cerothen/themis/server/internal/exestamp"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/release"
	"github.com/Cerothen/themis/server/internal/signing"
)

// MaxSize bounds an upload.
const MaxSize = 200 << 20

// Package is one stored agent build.
type Package struct {
	ID          string `json:"id"`
	OS          string `json:"os"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	PackageName string `json:"packageName,omitempty"`
	VersionCode int64  `json:"versionCode,omitempty"`
	MinSDK      int    `json:"minSdk,omitempty"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	SignedBy    string `json:"signedBy,omitempty" doc:"Hex SHA-256 of the certificate the server signed it with"`
	IsDefault   bool   `json:"isDefault"`
	Debug       bool   `json:"debug" doc:"A debug build: it keeps a log and accepts a test PIN"`
	CreatedAt   string `json:"createdAt"`
}

var (
	// ErrNotFound means there is no such package.
	ErrNotFound = errors.New("not found")
	// ErrInvalid wraps upload problems the person can fix.
	ErrInvalid = errors.New("invalid package")
)

// Store keeps packages under dataDir/agents.
type Store struct {
	DB      *sql.DB
	DataDir string
	// Signing is the key every app is signed with.
	Signing *signing.Key

	resign sync.Mutex
}

// File is where a package's bytes are kept.
func (s *Store) File(id string) string { return filepath.Join(s.DataDir, "agents", id) }

// Signed reports whether the server signs the packages of an OS, and reads their version itself.
func Signed(osName string) bool { return osName == "android" || osName == "windows" }

// unzip replaces a .zip around the Android or Windows app with the app in it. An .apk is a zip as
// well, but has no other .apk beside its manifest.
func unzip(path, osName string) error {
	ext := map[string]string{"android": ".apk", "windows": ".exe"}[osName]
	z, err := zip.OpenReader(path)
	if ext == "" || err != nil {
		if err == nil {
			_ = z.Close()
		}
		return nil // not a zip: what it is gets checked later
	}
	defer z.Close()
	var app *zip.File
	for _, f := range z.File {
		if f.Name == "AndroidManifest.xml" {
			return nil
		}
		if strings.EqualFold(filepath.Ext(f.Name), ext) {
			if app != nil {
				return errors.Join(ErrInvalid, errors.New("the .zip holds more than one "+ext+" file"))
			}
			app = f
		}
	}
	if app == nil {
		return errors.Join(ErrInvalid, errors.New("there is no "+ext+" file in the .zip"))
	}
	r, err := app.Open()
	if err != nil {
		return errors.Join(ErrInvalid, err)
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return errors.Join(ErrInvalid, err)
	}
	if len(b) > MaxSize {
		return errors.Join(ErrInvalid, errors.New("the file is too large"))
	}
	return os.WriteFile(path, b, 0o600)
}

// Add stores an upload. The Android and Windows apps are inspected for their version; other
// platforms need one typed in. The first package of an OS becomes its default.
func (s *Store) Add(ctx context.Context, osName, name, version, user string, r io.Reader) (*Package, error) {
	if err := os.MkdirAll(filepath.Join(s.DataDir, "agents"), 0o700); err != nil {
		return nil, err
	}
	id := ids.New()
	tmp := s.File(id) + ".upload"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp)
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, MaxSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if size == 0 || size > MaxSize {
		return nil, errors.Join(ErrInvalid, errors.New("the file is empty or too large"))
	}
	if err := unzip(tmp, osName); err != nil {
		return nil, err
	}
	p := Package{ID: id, OS: osName, Name: name, Version: version, SHA256: hex.EncodeToString(h.Sum(nil)), Size: size}
	s.resign.Lock()
	defer s.resign.Unlock()
	if osName == "android" {
		info, err := release.Inspect(tmp)
		if err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		p.Version, p.PackageName, p.VersionCode, p.MinSDK, p.Debug = info.VersionName, info.Package, info.VersionCode, info.MinSDK, info.Debug
		var other string
		err = s.DB.QueryRowContext(ctx, `SELECT package_name FROM agent_package WHERE os = 'android' AND package_name <> ? LIMIT 1`, info.Package).Scan(&other)
		if err == nil {
			return nil, errors.Join(ErrInvalid, errors.New("the app id differs from the stored "+other+"; devices could not update to it"))
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	if osName == "windows" {
		b, err := os.ReadFile(tmp)
		if err != nil {
			return nil, err
		}
		if p.Version, err = exestamp.Version(b); err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		p.Debug = exestamp.Debug(b)
	}
	if Signed(osName) {
		if err := s.sign(ctx, tmp, &p); err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
	}
	if p.Version == "" {
		return nil, errors.Join(ErrInvalid, errors.New("a version is required"))
	}
	if p.Name == "" {
		p.Name = p.OS + " " + p.Version
	}
	if err := os.Rename(tmp, s.File(id)); err != nil {
		return nil, err
	}
	var by any
	if user != "" {
		by = user
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO agent_package (id, name, created_by, updated_by, os, version, package_name, version_code, min_sdk, sha256, size, signed_by, debug, is_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOT EXISTS (SELECT 1 FROM agent_package WHERE os = ? AND is_default = 1))`,
		id, p.Name, by, by, p.OS, p.Version, p.PackageName, p.VersionCode, p.MinSDK, p.SHA256, p.Size, p.SignedBy, p.Debug, p.OS)
	if err != nil {
		os.Remove(s.File(id))
		return nil, err
	}
	return s.Get(ctx, id)
}

// sign signs the app at path with the server's key, in place, and notes what changed in p.
func (s *Store) sign(ctx context.Context, path string, p *Package) error {
	cert, key, err := s.Signing.Get()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if p.OS == "windows" {
		b, err = exestamp.Sign(ctx, b, nil, cert, key)
	} else {
		b, err = apkstamp.Sign(b, cert, key)
	}
	if err != nil {
		return err
	}
	tmp := path + ".signed"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	p.SHA256, p.Size, p.SignedBy = hex.EncodeToString(sum[:]), int64(len(b)), signing.Fingerprint(cert)
	return nil
}

// Resign signs every stored app that carries another key's signature. It runs after the key
// changed and at every start, which finishes a run that was cut short.
func (s *Store) Resign(ctx context.Context) error {
	s.resign.Lock()
	defer s.resign.Unlock()
	l, err := s.List(ctx)
	if err != nil || len(l) == 0 {
		return err
	}
	info, err := s.Signing.Info()
	if err != nil {
		return err
	}
	for _, p := range l {
		if !Signed(p.OS) || p.SignedBy == info.Fingerprint {
			continue
		}
		if err := s.sign(ctx, s.File(p.ID), &p); err != nil {
			return fmt.Errorf("sign %s: %w", p.Name, err)
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE agent_package SET sha256 = ?, size = ?, signed_by = ? WHERE id = ?`, p.SHA256, p.Size, p.SignedBy, p.ID); err != nil {
			return err
		}
	}
	return nil
}

// FindDebug looks into the packages stored before the server noted which are debug builds.
func (s *Store) FindDebug(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, os FROM agent_package WHERE debug IS NULL`)
	if err != nil {
		return err
	}
	var l []Package
	for rows.Next() {
		var p Package
		if err := rows.Scan(&p.ID, &p.OS); err != nil {
			_ = rows.Close()
			return err
		}
		l = append(l, p)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	var failed error
	for _, p := range l {
		if p.Debug, err = isDebug(p.OS, s.File(p.ID)); err == nil {
			_, err = s.DB.ExecContext(ctx, `UPDATE agent_package SET debug = ? WHERE id = ?`, p.Debug, p.ID)
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

func isDebug(osName, path string) (bool, error) {
	switch osName {
	case "android":
		info, err := release.Inspect(path)
		return err == nil && info.Debug, err
	case "windows":
		b, err := os.ReadFile(path)
		return err == nil && exestamp.Debug(b), err
	}
	return false, nil
}

const cols = `id, os, name, version, package_name, version_code, min_sdk, sha256, size, signed_by, is_default, COALESCE(debug, 0), created_at`

func scan(row interface{ Scan(...any) error }) (*Package, error) {
	var p Package
	err := row.Scan(&p.ID, &p.OS, &p.Name, &p.Version, &p.PackageName, &p.VersionCode, &p.MinSDK, &p.SHA256, &p.Size, &p.SignedBy, &p.IsDefault, &p.Debug, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

// Get returns one package.
func (s *Store) Get(ctx context.Context, id string) (*Package, error) {
	return scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM agent_package WHERE id = ?`, id))
}

// Default is the package an OS downloads.
func (s *Store) Default(ctx context.Context, osName string) (*Package, error) {
	return scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM agent_package WHERE os = ? AND is_default = 1`, osName))
}

// List returns every package, newest first.
func (s *Store) List(ctx context.Context) ([]Package, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM agent_package ORDER BY os, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Package{}
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// SetDefault makes a package the one its OS downloads.
func (s *Store) SetDefault(ctx context.Context, id string) error {
	p, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE agent_package SET is_default = 0 WHERE os = ?`, p.OS); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_package SET is_default = 1 WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete removes a package and its file. The default cannot be removed while
// others of its OS exist.
func (s *Store) Delete(ctx context.Context, id string) error {
	p, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if p.IsDefault {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM agent_package WHERE os = ?`, p.OS).Scan(&n); err != nil {
			return err
		}
		if n > 1 {
			return errors.Join(ErrInvalid, errors.New("make another package the default first"))
		}
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM agent_package WHERE id = ?`, id); err != nil {
		return err
	}
	if err := os.Remove(s.File(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Download serves an OS's default package. It is public: a new device has no
// credentials yet.
func (s *Store) Download(osName string, w http.ResponseWriter, r *http.Request) {
	p, err := s.Default(r.Context(), osName)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "no app package has been uploaded for this system", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not read the package", http.StatusInternalServerError)
		return
	}
	ext := map[string]string{"android": ".apk", "windows": ".exe", "macos": ".pkg", "ios": ".ipa"}[p.OS]
	if p.OS == "android" {
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	}
	w.Header().Set("Content-Disposition", `attachment; filename="themis-`+p.OS+ext+`"`)
	f, err := os.Open(s.File(p.ID))
	if err != nil {
		http.Error(w, "the package file is missing", http.StatusNotFound)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "the package file is missing", http.StatusNotFound)
		return
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// Preconfigured is an OS's default app with a server's address and an enrolment ticket built in.
func (s *Store) Preconfigured(ctx context.Context, osName string, settings []byte) ([]byte, error) {
	p, err := s.Default(ctx, osName)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(s.File(p.ID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if osName != "windows" {
		// The settings of an APK sit beside its signature.
		return apkstamp.Stamp(b, settings)
	}
	cert, key, err := s.Signing.Get()
	if err != nil {
		return nil, err
	}
	return exestamp.Sign(ctx, b, settings, cert, key)
}
