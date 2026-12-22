//go:build !windows

package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// owner must own the helper's folders. Tests aren't always root.
var owner = uint32(0)

// trusted makes sure dir is a real folder of root that not everyone can write to.
func trusted(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || !ok || s.Uid != owner || st.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("%s must be a folder that belongs to root and that not everyone can write to", dir)
	}
	return nil
}

func helperReady(dir string) bool { return trusted(dir) == nil && writable(dir) }

// ask leaves the version for the helper, whole or not at all.
func ask(dir, v string) error {
	f, err := os.CreateTemp(dir, ".request-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(v + "\n")
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, requestFile))
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// Requested takes the version the service asked for; "" when there is none. The service's
// account can write to the folder, so the file is not trusted: no links, small, and gone
// before it is used, so that a bad one can't come back.
func Requested(dir string) (string, error) {
	if err := trusted(dir); err != nil {
		return "", err
	}
	p := filepath.Join(dir, requestFile)
	fd, err := syscall.Open(p, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if errors.Is(err, syscall.ENOENT) {
		return "", nil
	}
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(p))
	}
	f := os.NewFile(uintptr(fd), p)
	defer f.Close()
	st, err := f.Stat()
	if err = errors.Join(err, os.RemoveAll(p)); err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("the request is not a file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if !valid(v) {
		return "", errors.New("the request names no version")
	}
	return v, nil
}

// Report tells the service how it went.
func Report(dir string, o Outcome) error {
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := trusted(dir); err != nil {
		return err
	}
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, statusFile+".new")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, statusFile))
}

// Restart becomes the program at exe, with the same arguments and process id.
func Restart(exe string) error { return syscall.Exec(exe, os.Args, os.Environ()) }
