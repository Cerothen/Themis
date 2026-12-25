// Package backup writes the whole data directory, with a consistent copy of the
// database, to a .tar.gz archive and restores one into an empty data directory.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/internal/version"
)

// Format is the archive layout version written to manifest.json.
const Format = 1

const manifestName = "manifest.json"

// Manifest describes an archive.
type Manifest struct {
	Format    int    `json:"format"`
	Version   string `json:"version"`
	CreatedAt string `json:"createdAt"`
	Media     bool   `json:"media"`
}

// screenshotsDir is left out unless media is asked for: screenshots are large and short-lived.
var screenshotsDir = filepath.Join("media", "screenshots")

// Write streams an archive of dataDir to w. The database is copied with VACUUM INTO,
// which is safe while the server runs.
func Write(ctx context.Context, d *sql.DB, dataDir string, w io.Writer, media bool) error {
	tmp, err := os.MkdirTemp(dataDir, ".backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, db.FileName)
	if _, err := d.ExecContext(ctx, `VACUUM INTO ?`, snap); err != nil {
		return fmt.Errorf("copy database: %w", err)
	}

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	m, _ := json.Marshal(Manifest{Format: Format, Version: version.Version, CreatedAt: time.Now().UTC().Format(time.RFC3339), Media: media})
	if err := tw.WriteHeader(&tar.Header{Name: manifestName, Mode: 0o600, Size: int64(len(m)), ModTime: time.Now()}); err != nil {
		return err
	}
	if _, err := tw.Write(m); err != nil {
		return err
	}
	if err := addFile(tw, snap, db.FileName); err != nil {
		return err
	}
	err = filepath.WalkDir(dataDir, func(p string, e fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p != dataDir {
			return nil // deleted while the server runs
		}
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dataDir, p)
		switch {
		case rel == ".":
			return nil
		case strings.HasPrefix(e.Name(), ".backup-"), strings.HasPrefix(e.Name(), asidePrefix), strings.HasPrefix(rel, db.FileName), rel == manifestName:
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		case rel == Dir && e.IsDir():
			return fs.SkipDir
		case !media && (rel == screenshotsDir || rel == filepath.Join("media", "transfers")):
			return fs.SkipDir
		case e.IsDir():
			return tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: filepath.ToSlash(rel) + "/", Mode: 0o700, ModTime: time.Now()})
		case !e.Type().IsRegular():
			return nil
		}
		if err := addFile(tw, p, filepath.ToSlash(rel)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func addFile(tw *tar.Writer, src, name string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, fi.Size())
	return err
}

// ErrNotEmpty means the data directory already holds a database.
var ErrNotEmpty = errors.New("data directory already has a database; stop the server and use --force to move it aside")

// asidePrefix names the folder inside the data directory that a forced restore moves the
// old files into. It stays inside so restores work when the data directory is a mount
// point (a Docker volume), and backups leave it out.
const asidePrefix = ".before-restore-"

// Restore unpacks an archive into dataDir. With force, the files already there are first
// moved into dataDir/.before-restore-<time>; that path is returned. The server must be
// stopped. Migrations run on its next start.
func Restore(r io.Reader, dataDir string, force bool) (moved string, err error) {
	if _, err := os.Stat(filepath.Join(dataDir, db.FileName)); err == nil {
		if !force {
			return "", ErrNotEmpty
		}
		if moved, err = moveAside(dataDir); err != nil {
			return "", err
		}
	}
	defer func() {
		if err != nil && moved != "" {
			if putBack(dataDir, moved) == nil {
				moved = ""
			}
		}
	}()
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return moved, err
	}
	gz, err := gzip.NewReader(r)
	if err != nil {
		return moved, fmt.Errorf("not a backup archive: %w", err)
	}
	tr := tar.NewReader(gz)
	first := true
	sawDB := false
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return moved, fmt.Errorf("read archive: %w", err)
		}
		if first {
			first = false
			var m Manifest
			if h.Name != manifestName || json.NewDecoder(io.LimitReader(tr, 4096)).Decode(&m) != nil {
				return moved, errors.New("not a backup archive: no manifest")
			}
			if m.Format > Format {
				return moved, fmt.Errorf("archive format %d is newer than this server understands (%d); update the server first", m.Format, Format)
			}
			continue
		}
		name := path.Clean(h.Name)
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, `\`) {
			return moved, fmt.Errorf("unsafe path in archive: %q", h.Name)
		}
		local := filepath.FromSlash(name)
		if !filepath.IsLocal(local) { // the names Windows keeps for itself, too
			return moved, fmt.Errorf("unsafe path in archive: %q", h.Name)
		}
		dst := filepath.Join(dataDir, local)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o700); err != nil {
				return moved, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
				return moved, err
			}
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return moved, err
			}
			_, cerr := io.Copy(f, tr)
			if err := errors.Join(cerr, f.Close()); err != nil {
				return moved, err
			}
			sawDB = sawDB || name == db.FileName
		default:
			return moved, fmt.Errorf("unsupported entry in archive: %q", h.Name)
		}
	}
	if !sawDB {
		return moved, errors.New("archive has no database")
	}
	return moved, nil
}

func moveAside(dataDir string) (string, error) {
	aside := filepath.Join(dataDir, asidePrefix+time.Now().UTC().Format("20060102-150405"))
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(aside, 0o700); err != nil {
		return "", err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), asidePrefix) {
			continue
		}
		if err := os.Rename(filepath.Join(dataDir, e.Name()), filepath.Join(aside, e.Name())); err != nil {
			return aside, err
		}
	}
	return aside, nil
}

// putBack undoes moveAside after a failed restore.
func putBack(dataDir, aside string) error {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if p := filepath.Join(dataDir, e.Name()); p != aside && !strings.HasPrefix(e.Name(), asidePrefix) {
			os.RemoveAll(p)
		}
	}
	old, err := os.ReadDir(aside)
	if err != nil {
		return err
	}
	for _, e := range old {
		if err := os.Rename(filepath.Join(aside, e.Name()), filepath.Join(dataDir, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(aside)
}
