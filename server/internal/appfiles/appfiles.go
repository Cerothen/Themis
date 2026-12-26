// Package appfiles keeps the software parents put on devices: uploaded installers, and entries that
// name an app of a store or a package manager.
package appfiles

import (
	"archive/zip"
	"cmp"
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

// SourceFile is the source of an uploaded file; the others are in sources.
const SourceFile = "file"

// sources are the stores and package managers an entry can name, with the system each is for.
// Another one, such as F-Droid, needs an entry here, a check of its ids in the API and an agent that knows it.
var sources = map[string]string{"play": "android", "appstore": "ios", "winget": "windows", "chocolatey": "windows"}

// File is one version of a software: an uploaded installer, or what a store calls it.
type File struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	OS          string `json:"os" enum:"android,ios,windows,macos"`
	Source      string `json:"source" enum:"file,play,appstore,winget,chocolatey" doc:"file: uploaded to this server. Otherwise devices get it from there"`
	StoreID     string `json:"storeId,omitempty" doc:"What the store or package manager calls it"`
	FileName    string `json:"fileName,omitempty"`
	PackageName string `json:"packageName,omitempty" doc:"The id that software groups and the lists of installed apps use. Android tells it; for a Windows program it is typed in"`
	Version     string `json:"version,omitempty"`
	VersionCode int64  `json:"versionCode,omitempty"`
	MinSDK      int    `json:"minSdk,omitempty"`
	Arguments   string `json:"arguments,omitempty" doc:"Windows: passed to the installer so that it asks no questions"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	Active      bool   `json:"active" doc:"The copy that devices get when a software group asks for this software"`
	CreatedAt   string `json:"createdAt"`
}

var (
	// ErrNotFound means there is no such file.
	ErrNotFound = errors.New("not found")
	// ErrInvalid wraps upload problems the person can fix.
	ErrInvalid = errors.New("invalid file")
)

// kinds is what can be installed, by the end of the file's name.
var kinds = map[string]string{".apk": "android", ".apks": "android", ".apkm": "android", ".xapk": "android", ".exe": "windows", ".msi": "windows", ".msix": "windows", ".appx": "windows", ".msixbundle": "windows", ".appxbundle": "windows", ".pkg": "macos", ".dmg": "macos"}

// same finds the copies of one software: by its id, or by its name while it has none.
const same = `coalesce(nullif(lower(package_name), ''), lower(name))`

func key(f *File) string {
	if f.PackageName != "" {
		return strings.ToLower(f.PackageName)
	}
	return strings.ToLower(f.Name)
}

// Store keeps the files under dataDir/apps.
type Store struct {
	DB      *sql.DB
	DataDir string
}

// Path is where a file's bytes are kept.
func (s *Store) Path(id string) string { return filepath.Join(s.DataDir, "apps", id) }

// Add stores an upload. The system comes from the file's name; what the file says about itself fills
// the fields of in that are empty, and an Android app's id and version always come from the file.
func (s *Store) Add(ctx context.Context, in File, user string, r io.Reader) (*File, error) {
	f := File{ID: ids.New(), Name: strings.TrimSpace(in.Name), Source: SourceFile, FileName: path.Base(strings.ReplaceAll(in.FileName, `\`, "/")),
		PackageName: strings.TrimSpace(in.PackageName), Version: strings.TrimSpace(in.Version), Arguments: strings.TrimSpace(in.Arguments)}
	ext := strings.ToLower(path.Ext(f.FileName))
	f.OS = kinds[ext]
	if f.OS == "" {
		return nil, invalid("upload an .apk, .apks, .apkm, .xapk, .exe, .msi, .msix, .appx, .pkg or .dmg file")
	}
	if in.OS != "" && in.OS != f.OS {
		return nil, invalid("this file is for another system: " + f.OS)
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
		return nil, invalid("the file is empty")
	}
	return s.keep(ctx, f, tmp, ext, user)
}

// AddSaved moves an Android app that a device sent, which lies in file, into the library. It has to be
// the app want, with the checksum sum. The same file again gives the entry that is there, and had is true.
func (s *Store) AddSaved(ctx context.Context, file, want, sum, name, user string) (f *File, had bool, err error) {
	in := File{ID: ids.New(), Name: strings.TrimSpace(name), OS: "android", Source: SourceFile}
	if in.SHA256, in.Size, err = hash(file); err != nil {
		return nil, false, err
	}
	if !strings.EqualFold(in.SHA256, sum) {
		return nil, false, invalid("the file was damaged on the way; try again")
	}
	old, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM app_file WHERE source = 'file' AND os = 'android' AND package_name = ? AND sha256 = ? LIMIT 1`, want, in.SHA256))
	if !errors.Is(err, ErrNotFound) {
		return old, err == nil, err
	}
	ext := ".apks"
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, false, invalid("not an Android app")
	}
	for _, e := range z.File {
		if e.Name == "AndroidManifest.xml" {
			ext = ".apk"
			break
		}
	}
	z.Close()
	info, err := inspect(file, ext)
	if err != nil {
		return nil, false, errors.Join(ErrInvalid, err)
	}
	if info.Package != want {
		return nil, false, invalid("the device sent another app: " + info.Package)
	}
	in.FileName = want + "-" + strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, cut(cmp.Or(info.VersionName, "0"), 100)) + ext
	if err := os.MkdirAll(filepath.Join(s.DataDir, "apps"), 0o700); err != nil {
		return nil, false, err
	}
	f, err = s.keep(ctx, in, file, ext, user)
	return f, false, err
}

// keep reads what a stored file says about itself, moves it to its place and writes its row.
func (s *Store) keep(ctx context.Context, f File, tmp, ext, user string) (*File, error) {
	name := ""
	switch {
	case f.OS == "android":
		info, err := inspect(tmp, ext)
		if err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		f.PackageName, f.Version, f.VersionCode, f.MinSDK = info.Package, info.VersionName, info.VersionCode, info.MinSDK
		name = cmp.Or(info.Label, info.Package)
	case ext == ".exe":
		product, version := describe(tmp)
		name, f.Version = product, cmp.Or(f.Version, version)
	}
	if f.OS != "windows" {
		f.Arguments = ""
	}
	f.Name = cut(cmp.Or(f.Name, name, strings.TrimSuffix(f.FileName, path.Ext(f.FileName))), 120)
	f.Version = cut(f.Version, 100)
	if err := os.Rename(tmp, s.Path(f.ID)); err != nil {
		return nil, err
	}
	if err := s.insert(ctx, &f, user); err != nil {
		os.Remove(s.Path(f.ID))
		return nil, err
	}
	return s.Get(ctx, f.ID)
}

// AddEntry stores what a store or package manager calls a software. The caller has checked the id.
func (s *Store) AddEntry(ctx context.Context, in File, user string) (*File, error) {
	f := File{ID: ids.New(), Source: in.Source, StoreID: in.StoreID, OS: sources[in.Source], PackageName: strings.TrimSpace(in.PackageName)}
	if f.OS == "" {
		return nil, invalid("unknown source " + in.Source)
	}
	if f.Source == "play" {
		f.PackageName = f.StoreID
	}
	f.Name = cut(cmp.Or(strings.TrimSpace(in.Name), f.StoreID), 120)
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM app_file WHERE source = ? AND lower(store_id) = lower(?)`, f.Source, f.StoreID).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, invalid("this is in the list already")
	}
	if err := s.insert(ctx, &f, user); err != nil {
		return nil, err
	}
	return s.Get(ctx, f.ID)
}

// insert writes a row; the first copy of a software is the active one.
func (s *Store) insert(ctx context.Context, f *File, user string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO app_file (id, name, created_by, os, source, store_id, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size, is_active)
		VALUES (?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOT EXISTS (SELECT 1 FROM app_file WHERE os = ? AND is_active = 1 AND `+same+` = ?))`,
		f.ID, f.Name, user, f.OS, f.Source, f.StoreID, f.FileName, f.PackageName, f.Version, f.VersionCode, f.MinSDK, f.Arguments, f.SHA256, f.Size, f.OS, key(f))
	return err
}

// Update changes what a person may say about a software: its name, id, version and arguments.
func (s *Store) Update(ctx context.Context, id string, in File) (*File, error) {
	old, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	f := *old
	if f.Name = cut(strings.TrimSpace(in.Name), 120); f.Name == "" {
		return nil, invalid("a name is required")
	}
	if f.OS != "android" { // an Android app says itself what it is
		f.PackageName = strings.TrimSpace(in.PackageName)
		if f.Source == SourceFile {
			f.Version = cut(strings.TrimSpace(in.Version), 100)
		}
	}
	if f.OS == "windows" {
		f.Arguments = strings.TrimSpace(in.Arguments)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// With another id it may be a copy of another software now, and what it leaves needs an active copy.
	if key(old) != key(&f) {
		if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM app_file WHERE os = ? AND is_active = 1 AND id <> ? AND `+same+` = ?)`, f.OS, id, key(&f)).Scan(&f.Active); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE app_file SET name = ?, package_name = ?, version = ?, arguments = ?, is_active = ? WHERE id = ?`, f.Name, f.PackageName, f.Version, f.Arguments, f.Active, id); err != nil {
		return nil, err
	}
	if key(old) != key(&f) && old.Active {
		if _, err := tx.ExecContext(ctx, `UPDATE app_file SET is_active = 1 WHERE id = (SELECT id FROM app_file WHERE os = ? AND `+same+` = ? ORDER BY version_code DESC, created_at DESC LIMIT 1)`, old.OS, key(old)); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// Activate makes a copy the one that devices get.
func (s *Store) Activate(ctx context.Context, id string) (*File, error) {
	f, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE app_file SET is_active = 0 WHERE os = ? AND `+same+` = ?`, f.OS, key(f)); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE app_file SET is_active = 1 WHERE id = ?`, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

func invalid(text string) error { return errors.Join(ErrInvalid, errors.New(text)) }

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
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

func hash(file string) (sum string, size int64, err error) {
	f, err := os.Open(file)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	size, err = io.Copy(h, f)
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

const cols = `id, name, os, source, store_id, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size, is_active, created_at`

func scan(row interface{ Scan(...any) error }) (*File, error) {
	var f File
	err := row.Scan(&f.ID, &f.Name, &f.OS, &f.Source, &f.StoreID, &f.FileName, &f.PackageName, &f.Version, &f.VersionCode, &f.MinSDK, &f.Arguments, &f.SHA256, &f.Size, &f.Active, &f.CreatedAt)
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
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM app_file ORDER BY lower(name), created_at DESC, id DESC`)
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

// Delete removes a copy. Devices that have the app keep it. The active one can't go while there are others.
func (s *Store) Delete(ctx context.Context, id string) error {
	f, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if f.Active {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM app_file WHERE os = ? AND id <> ? AND `+same+` = ?`, f.OS, id, key(f)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return invalid("make another version the active one first")
		}
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM app_file WHERE id = ?`, id); err != nil {
		return err
	}
	if err := os.Remove(s.Path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
