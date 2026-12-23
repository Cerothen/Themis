// Package appfiles keeps the installers parents upload to put on devices.
package appfiles

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/release"
)

// MaxSize bounds an upload.
const MaxSize = 2 << 30

// maxBase bounds the app inside a bundle that is unpacked to read its name.
const maxBase = 1 << 30

// File is one uploaded installer.
type File struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	OS          string `json:"os" enum:"android,windows"`
	FileName    string `json:"fileName"`
	PackageName string `json:"packageName,omitempty"`
	Version     string `json:"version,omitempty"`
	VersionCode int64  `json:"versionCode,omitempty"`
	MinSDK      int    `json:"minSdk,omitempty"`
	Arguments   string `json:"arguments,omitempty" doc:"Windows: passed to the installer so that it asks no questions"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	CreatedAt   string `json:"createdAt"`
}

var (
	// ErrNotFound means there is no such file.
	ErrNotFound = errors.New("not found")
	// ErrInvalid wraps upload problems the person can fix.
	ErrInvalid = errors.New("invalid file")
)

// kinds is what can be installed, by the end of the file's name.
var kinds = map[string]string{".apk": "android", ".apks": "android", ".apkm": "android", ".xapk": "android", ".exe": "windows", ".msi": "windows", ".msix": "windows", ".appx": "windows", ".msixbundle": "windows", ".appxbundle": "windows"}

// Store keeps the files under dataDir/apps.
type Store struct {
	DB      *sql.DB
	DataDir string
}

// Path is where a file's bytes are kept.
func (s *Store) Path(id string) string { return filepath.Join(s.DataDir, "apps", id) }

// Add stores an upload. The system comes from the name; an Android app is opened to read its id and version.
func (s *Store) Add(ctx context.Context, name, fileName, arguments, user string, r io.Reader) (*File, error) {
	fileName = path.Base(strings.ReplaceAll(fileName, `\`, "/"))
	ext := strings.ToLower(path.Ext(fileName))
	f := File{ID: ids.New(), Name: strings.TrimSpace(name), OS: kinds[ext], FileName: fileName, Arguments: strings.TrimSpace(arguments)}
	if f.OS == "" {
		return nil, errors.Join(ErrInvalid, errors.New("upload an .apk, .apks, .apkm, .xapk, .exe, .msi, .msix or .appx file"))
	}
	if err := os.MkdirAll(filepath.Join(s.DataDir, "apps"), 0o700); err != nil {
		return nil, err
	}
	tmp := s.Path(f.ID) + ".upload"
	defer os.Remove(tmp)
	var err error
	if f.SHA256, f.Size, err = save(tmp, r, MaxSize); err != nil {
		return nil, err
	}
	if f.Size == 0 {
		return nil, errors.Join(ErrInvalid, errors.New("the file is empty"))
	}
	if f.OS == "android" {
		info, err := inspect(tmp, ext)
		if err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		f.PackageName, f.Version, f.VersionCode, f.MinSDK = info.Package, info.VersionName, info.VersionCode, info.MinSDK
		f.Arguments = ""
	}
	if f.Name == "" {
		if f.Name = strings.TrimSuffix(fileName, path.Ext(fileName)); f.PackageName != "" {
			f.Name = f.PackageName
		}
	}
	if len([]rune(f.Name)) > 120 {
		f.Name = string([]rune(f.Name)[:120])
	}
	if err := os.Rename(tmp, s.Path(f.ID)); err != nil {
		return nil, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO app_file (id, name, created_by, os, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size)
		VALUES (?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.Name, user, f.OS, f.FileName, f.PackageName, f.Version, f.VersionCode, f.MinSDK, f.Arguments, f.SHA256, f.Size); err != nil {
		os.Remove(s.Path(f.ID))
		return nil, err
	}
	return s.Get(ctx, f.ID)
}

func save(to string, r io.Reader, limit int64) (sum string, size int64, err error) {
	f, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && size > limit {
		err = errors.Join(ErrInvalid, errors.New("the file is too large"))
	}
	return hex.EncodeToString(h.Sum(nil)), size, err
}

// inspect reads an app, or the main part of an app that comes in several.
func inspect(file, ext string) (*release.Info, error) {
	if ext == ".apk" {
		return release.Inspect(file)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, errors.New("not a bundle of apps")
	}
	defer z.Close()
	var base *zip.File
	for _, e := range z.File {
		n := path.Base(e.Name)
		// "base.apk" by most tools, the app's own id by others; the parts for one screen or language are smaller.
		if !strings.HasSuffix(n, ".apk") || strings.HasPrefix(n, "config.") || strings.HasPrefix(n, "split_") {
			continue
		}
		if n == "base.apk" {
			base = e
			break
		}
		if base == nil || e.UncompressedSize64 > base.UncompressedSize64 {
			base = e
		}
	}
	if base == nil {
		return nil, errors.New("there is no app in this bundle")
	}
	r, err := base.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	tmp := file + ".base"
	defer os.Remove(tmp)
	if _, _, err := save(tmp, r, maxBase); err != nil {
		return nil, err
	}
	return release.Inspect(tmp)
}

const cols = `id, name, os, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size, created_at`

func scan(row interface{ Scan(...any) error }) (*File, error) {
	var f File
	err := row.Scan(&f.ID, &f.Name, &f.OS, &f.FileName, &f.PackageName, &f.Version, &f.VersionCode, &f.MinSDK, &f.Arguments, &f.SHA256, &f.Size, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &f, err
}

// Get returns one file.
func (s *Store) Get(ctx context.Context, id string) (*File, error) {
	return scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM app_file WHERE id = ?`, id))
}

// List returns every file by name, newest first within a name.
func (s *Store) List(ctx context.Context) ([]File, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM app_file ORDER BY lower(name), created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []File{}
	for rows.Next() {
		f, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

// Delete removes a file. Devices that have the app keep it.
func (s *Store) Delete(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM app_file WHERE id = ?`, id); err != nil {
		return err
	}
	if err := os.Remove(s.Path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
