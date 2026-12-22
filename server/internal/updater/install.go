package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/version"
)

// How this server can be updated.
const (
	BySelf   = "self"   // it replaces its own program
	ByHelper = "helper" // the service's helper does, as root
	ByHand   = "manual" // see Reason
)

// Install says how the server was installed and so how it is updated.
type Install struct {
	How    string `json:"how" enum:"self,helper,manual"`
	Reason string `json:"reason,omitempty" enum:"container,development,no_permission" doc:"Why it can't be updated from here"`
	Exe    string `json:"-"`
}

const program = "themis"

// Executable is the path of the running program, without links. Ask before an update moves it.
func Executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real
	}
	return exe
}

// Detect works out how the program at exe can be updated.
func Detect(exe, spool string) Install {
	in := Install{How: ByHand, Exe: exe}
	switch {
	case !valid(version.Version):
		in.Reason = "development"
	case exists("/.dockerenv") || exists("/run/.containerenv") || os.Getenv("KUBERNETES_SERVICE_HOST") != "":
		in.Reason = "container"
	case helperReady(spool):
		in.How = ByHelper
	case exe != "" && writable(filepath.Dir(exe)):
		in.How = BySelf
	default:
		in.Reason = "no_permission"
	}
	return in
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".update-*")
	if err != nil {
		return false
	}
	_ = f.Close()
	return os.Remove(f.Name()) == nil
}

// goarm is the ARM version this program was built for (release-server.sh).
const goarm = "v7"

func archiveName(v, goos, arch string) string {
	if arch == "arm" {
		arch += goarm
	}
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("%s_%s_%s_%s.%s", program, v[1:], goos, arch, ext)
}

func debName(v, arch string) string {
	if arch == "arm" {
		arch = "armhf"
	}
	return fmt.Sprintf("%s_%s_linux_%s.deb", program, v[1:], arch)
}

// unpack returns the program out of a release archive.
func unpack(archive []byte, goos string) ([]byte, error) {
	if goos == "windows" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		f, err := zr.Open(program + ".exe")
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readAll(f)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err != nil {
			return nil, fmt.Errorf("the archive has no %s: %w", program, err)
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == program {
			return readAll(tr)
		}
	}
}

func readAll(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxArchive+1))
	if err == nil && len(b) > maxArchive {
		err = errors.New("the program is too large")
	}
	return b, err
}

// replace puts the program of rel in place of exe. The old one stays beside it as .old
// until the next start, because Windows can't delete a running program.
func replace(ctx context.Context, c *http.Client, rel *Release, exe string) error {
	archive, err := rel.download(ctx, c, archiveName(rel.Version, runtime.GOOS, runtime.GOARCH))
	if err != nil {
		return err
	}
	bin, err := unpack(archive, runtime.GOOS)
	if err != nil {
		return err
	}
	next, old := exe+".new", exe+".old"
	if runtime.GOOS == "windows" {
		next = strings.TrimSuffix(exe, ".exe") + ".new.exe" // only .exe files can be started
	}
	_ = os.Remove(next)
	if err := os.WriteFile(next, bin, 0o755); err != nil {
		return err
	}
	defer os.Remove(next)
	if err := runs(ctx, next, rel.Version); err != nil {
		return err
	}
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(next, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	return nil
}

// runs starts a downloaded program, so that one that can't run here is never put in place.
func runs(ctx context.Context, bin, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return fmt.Errorf("the new program doesn't run here: %w", err)
	}
	if !strings.HasPrefix(string(out), want+" ") {
		return fmt.Errorf("the new program says it is %q, not %s", strings.TrimSpace(string(out)), want)
	}
	return nil
}

// Apply installs a release right now, as whoever runs this: the package where the Debian
// package is installed, else the program itself. It restarts the service when that is running.
func Apply(ctx context.Context, c *http.Client, rel *Release, exe string) error {
	if exists("/var/lib/dpkg/info/"+program+".list") && exe == "/usr/bin/"+program {
		return applyDeb(ctx, c, rel)
	}
	if err := replace(ctx, c, rel, exe); err != nil {
		return err
	}
	if exists("/run/systemd/system") {
		return run(ctx, "systemctl", "try-restart", program+".service")
	}
	return nil
}

func applyDeb(ctx context.Context, c *http.Client, rel *Release) error {
	name := debName(rel.Version, runtime.GOARCH)
	b, err := rel.download(ctx, c, name)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, b, 0o600); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "dpkg-deb", "--field", file, "Package").Output()
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	if got := strings.TrimSpace(string(out)); got != program {
		return fmt.Errorf("%s holds the package %q", name, got)
	}
	// The package restarts the service itself. Changes to the configuration file are kept.
	return run(ctx, "dpkg", "--force-confold", "-i", file)
}

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Cleanup removes what the last update left beside the program.
func Cleanup(exe string) {
	for _, ext := range []string{".old", ".new"} {
		_ = os.Remove(exe + ext)
	}
}
