package release

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/shogo82148/androidbinary/apk"

	"github.com/Cerothen/themis/server/internal/ids"
)

// LibraryAPK is an app a guardian uploaded to install on tablets.
type LibraryAPK struct {
	ID          string `json:"id"`
	Package     string `json:"package"`
	Label       string `json:"label"`
	VersionCode int64  `json:"versionCode"`
	VersionName string `json:"versionName"`
	MinSDK      int    `json:"minSdk"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	UploadedAt  string `json:"uploadedAt" format:"date-time"`
}

// Library keeps uploaded APKs: metadata in the apk table, files under media/apks.
type Library struct {
	DB      *sql.DB
	DataDir string
}

// ErrNotFound means no APK has that id.
var ErrNotFound = errors.New("no such APK")

func (l *Library) dir() string { return filepath.Join(l.DataDir, "media", "apks") }

// File is where an APK's bytes are kept.
func (l *Library) File(id string) string { return filepath.Join(l.dir(), id+".apk") }

// Add stores an uploaded APK. Uploading the same package and version again replaces it.
func (l *Library) Add(ctx context.Context, body []byte, guardianID string) (*LibraryAPK, error) {
	if err := os.MkdirAll(l.dir(), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(l.dir(), "upload-*.apk")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(body)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return nil, werr
	}
	info, err := Inspect(tmp.Name())
	if err != nil {
		return nil, &InvalidError{err.Error()}
	}
	label := ""
	if p, err := apk.OpenFile(tmp.Name()); err == nil {
		label, _ = p.Label(nil)
		p.Close()
	}
	var old string
	_ = l.DB.QueryRowContext(ctx, `SELECT id FROM apk WHERE package_name = ? AND version_code = ?`, info.Package, info.VersionCode).Scan(&old)
	id := ids.New()
	if err := os.Rename(tmp.Name(), l.File(id)); err != nil {
		return nil, err
	}
	var by any
	if guardianID != "" {
		by = guardianID
	}
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if old != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM apk WHERE id = ?`, old); err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	if _, err := tx.ExecContext(ctx, `INSERT INTO apk (id, package_name, label, version_code, version_name, min_sdk, sha256, size, uploaded_by, uploaded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, info.Package, label, info.VersionCode, info.VersionName, info.MinSDK, info.SHA256, info.Size, by, now); err != nil {
		os.Remove(l.File(id))
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		os.Remove(l.File(id))
		return nil, err
	}
	if old != "" {
		os.Remove(l.File(old))
	}
	return l.Get(ctx, id)
}

const libCols = `id, package_name, label, version_code, version_name, min_sdk, sha256, size, uploaded_at`

func scanLib(r interface{ Scan(...any) error }) (*LibraryAPK, error) {
	a := &LibraryAPK{}
	err := r.Scan(&a.ID, &a.Package, &a.Label, &a.VersionCode, &a.VersionName, &a.MinSDK, &a.SHA256, &a.Size, &a.UploadedAt)
	return a, err
}

// Get returns one APK.
func (l *Library) Get(ctx context.Context, id string) (*LibraryAPK, error) {
	a, err := scanLib(l.DB.QueryRowContext(ctx, `SELECT `+libCols+` FROM apk WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// List returns every uploaded APK, by label.
func (l *Library) List(ctx context.Context) ([]LibraryAPK, error) {
	rows, err := l.DB.QueryContext(ctx, `SELECT `+libCols+` FROM apk ORDER BY lower(coalesce(nullif(label, ''), package_name)), version_code DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LibraryAPK{}
	for rows.Next() {
		a, err := scanLib(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// Delete removes an APK and its file.
func (l *Library) Delete(ctx context.Context, id string) error {
	res, err := l.DB.ExecContext(ctx, `DELETE FROM apk WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return os.Remove(l.File(id))
}

// InvalidError means the upload isn't a usable APK.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }
