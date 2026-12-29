package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
)

const chunk = 1 << 20

// safe turns a path from the web app into one of this computer; never one of the agent's own files,
// however it is written.
func (a *Agent) safe(path string) (string, error) {
	p := filepath.Clean(filepath.FromSlash(path))
	if runtime.GOOS == "windows" {
		p = strings.TrimLeft(filepath.FromSlash(path), `\`)
		if len(p) == 2 && p[1] == ':' { // before Clean, which makes "C:." of it: the drive's current folder
			p += `\`
		}
		p = filepath.Clean(p)
		// Only plain drive paths: no network shares, devices or second streams of a file.
		if len(p) < 3 || p[1] != ':' || strings.Contains(p[2:], ":") {
			return "", errors.New("give a path on one of the drives, such as C:/Users")
		}
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("give a full path")
	}
	real := p
	for at := p; ; at = filepath.Dir(at) {
		if r, err := filepath.EvalSymlinks(at); err == nil {
			real = r + strings.TrimPrefix(p, at)
			break
		}
		if filepath.Dir(at) == at {
			break
		}
	}
	own, err := filepath.EvalSymlinks(a.dir)
	if err != nil {
		own = a.dir
	}
	for _, x := range []string{p, real} {
		if inside(x, own) {
			return "", errors.New("this folder is off limits")
		}
	}
	return p, nil
}

// inside reports whether path is dir or lies in it, however the two are written.
func inside(path, dir string) bool {
	p, d := strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(dir))
	return p == d || strings.HasPrefix(p, strings.TrimSuffix(d, string(filepath.Separator))+string(filepath.Separator))
}

// change refuses what would change the agent itself: its program, which runs as the system, and,
// for something that goes away, the folders above the program and above the agent's own files.
func (a *Agent) change(path string, away bool) error {
	if err := direct(path); err != nil {
		return err
	}
	names := []string{path}
	if real, err := filepath.EvalSymlinks(path); err == nil { // also a short name, such as PROGRA~1
		names = append(names, real)
	}
	own := []string{a.dir}
	if self, err := os.Executable(); err == nil {
		own = append(own, filepath.Dir(self))
	}
	for _, dir := range own {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		for _, p := range names {
			if inside(p, dir) || away && inside(dir, p) {
				return errors.New("the app that manages this computer is there; it can't be changed")
			}
		}
	}
	return nil
}

// direct refuses to change something behind a link. A child can turn a folder of theirs into a link
// to one of Windows', and the agent, which may write there, would do for them what they can't.
func direct(path string) error {
	dir := filepath.Dir(path)
	for at := dir; ; at = filepath.Dir(at) {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			if !strings.EqualFold(filepath.Clean(real), at) {
				return errors.New("this folder is a link; go to " + filepath.Join(real, strings.TrimPrefix(dir, at)) + " instead")
			}
			return nil
		}
		if _, err := os.Lstat(at); err == nil {
			return errors.New("this folder is a link that leads nowhere")
		}
		if filepath.Dir(at) == at {
			return nil
		}
	}
}

// drives lists what "/" holds on Windows.
func drives() []map[string]any {
	var out []map[string]any
	for c := 'A'; c <= 'Z'; c++ {
		if fi, err := os.Stat(string(c) + `:\`); err == nil {
			out = append(out, map[string]any{"name": string(c) + ":", "dir": true, "size": 0, "modified": fi.ModTime().UTC().Format(time.RFC3339)})
		}
	}
	return out
}

func (a *Agent) files(ctx context.Context, kind string, p payload) (map[string]any, error) {
	if kind == "file_list" && runtime.GOOS == "windows" && strings.Trim(p.Path, `/\`) == "" {
		return map[string]any{"entries": drives()}, nil
	}
	path, err := a.safe(p.Path)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	first := time.Now().After(a.filesUntil)
	a.filesUntil = time.Now().Add(2 * time.Minute)
	a.mu.Unlock()
	if first { // the rest of the visit is told by the icon beside the clock
		a.tell("files_title", "files_text")
	}
	switch kind {
	case "file_list":
		return list(path)
	case "file_mkdir":
		if err := a.change(path, false); err != nil {
			return nil, err
		}
		return said(""), os.MkdirAll(path, 0o755)
	case "file_delete":
		if filepath.Dir(path) == path {
			return nil, errors.New("a whole drive can't be deleted")
		}
		if err := a.change(path, true); err != nil {
			return nil, err
		}
		if _, err := os.Lstat(path); err != nil {
			return nil, errors.New("it isn't there")
		}
		return said(""), os.RemoveAll(path)
	case "file_get":
		return said(""), a.sendFile(ctx, p.TransferID, path)
	case "file_put":
		if err := a.change(path, false); err != nil {
			return nil, err
		}
		return said(""), a.takeFile(ctx, p.TransferID, path, p.Size, p.SHA256)
	}
	return nil, errors.New("not supported by this version")
}

func list(dir string) (map[string]any, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("the folder can't be read")
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
	})
	out := []map[string]any{}
	for _, e := range entries[:min(len(entries), 5000)] {
		m := map[string]any{"name": e.Name(), "dir": e.IsDir(), "size": 0}
		if fi, err := e.Info(); err == nil {
			m["modified"] = fi.ModTime().UTC().Format(time.RFC3339)
			if !e.IsDir() {
				m["size"] = fi.Size()
			}
		}
		out = append(out, m)
	}
	return map[string]any{"entries": out}, nil
}

// again tries a dropped connection a few times; an answer from the server is final.
func again[T any](ctx context.Context, f func() (T, error)) (T, error) {
	for wait := 2 * time.Second; ; wait *= 2 {
		v, err := f()
		var no *api.Refused
		if err == nil || errors.As(err, &no) || errors.Is(err, api.ErrRevoked) || wait > 16*time.Second {
			return v, err
		}
		select {
		case <-ctx.Done():
			return v, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (a *Agent) sendFile(ctx context.Context, id, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return errors.New("the file can't be read")
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return errors.New("only files can be copied")
	}
	total := fi.Size()
	for at := int64(0); ; {
		buf := make([]byte, min(chunk, total-at))
		if _, err := f.ReadAt(buf, at); err != nil && !(errors.Is(err, io.EOF) && len(buf) == 0) {
			return errors.New("the file changed while it was read")
		}
		next, err := again(ctx, func() (int64, error) { return a.Client.PutChunk(ctx, id, at, total, buf) })
		if err != nil {
			return err
		}
		if next >= total {
			return nil
		}
		if next == at {
			return errors.New("the transfer is stuck")
		}
		at = next
	}
}

func (a *Agent) takeFile(ctx context.Context, id, path string, size int64, sum string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".part-*")
	if err != nil {
		return errors.New("the file can't be saved there")
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	for at := int64(0); at < size; {
		b, err := again(ctx, func() ([]byte, error) { return a.Client.GetChunk(ctx, id, at) })
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return errors.New("the file ended early")
		}
		if _, err := io.MultiWriter(f, h).Write(b); err != nil {
			return err
		}
		at += int64(len(b))
	}
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(sum) {
		return errors.New("the file was damaged on the way")
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
