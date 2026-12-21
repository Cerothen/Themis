package backup

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
)

// Dir is the folder in the data directory that scheduled backups go to.
const Dir = "backups"

const ageMagic = "age-encryption.org/"

// Decrypt returns r unchanged unless it is an age-encrypted archive, which it
// opens with the passphrase.
func Decrypt(r io.Reader, passphrase string) (io.Reader, error) {
	br := bufio.NewReader(r)
	head, _ := br.Peek(len(ageMagic))
	if !bytes.Equal(head, []byte(ageMagic)) {
		return br, nil
	}
	if passphrase == "" {
		return nil, errors.New("this backup is encrypted; set the passphrase")
	}
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	return age.Decrypt(br, id)
}

// WriteFile writes a backup into dataDir/backups, encrypted when a passphrase
// is given, and returns the file name and size.
func WriteFile(ctx context.Context, d *sql.DB, dataDir, passphrase string, media bool, now time.Time) (name string, size int64, err error) {
	dir := filepath.Join(dataDir, Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, err
	}
	name = "themis-" + now.UTC().Format("20060102-150405") + ".tar.gz"
	if passphrase != "" {
		name += ".age"
	}
	tmp, err := os.CreateTemp(dir, ".partial-")
	if err != nil {
		return "", 0, err
	}
	defer func() {
		tmp.Close()
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	var w io.WriteCloser = tmp
	if passphrase != "" {
		rec, err := age.NewScryptRecipient(passphrase)
		if err != nil {
			return "", 0, err
		}
		if w, err = age.Encrypt(tmp, rec); err != nil {
			return "", 0, err
		}
	}
	if err = Write(ctx, d, dataDir, w, media); err != nil {
		return "", 0, err
	}
	if passphrase != "" {
		if err = w.Close(); err != nil {
			return "", 0, err
		}
	}
	fi, err := tmp.Stat()
	if err != nil {
		return "", 0, err
	}
	return name, fi.Size(), os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// Prune removes the oldest backup files beyond keep (0 keeps all).
func Prune(dataDir string, keep int) error {
	if keep <= 0 {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(dataDir, Dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "themis-") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dataDir, Dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}
