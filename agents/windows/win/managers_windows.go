package win

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/UserExistsError/conpty"
	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
)

const (
	listLimit    = 3 * time.Minute
	installLimit = time.Hour
)

// Answers of winget that are no failure, or that call for another way.
const (
	wingetNoInstaller = 0x8A150010 // nothing fits, for one with --scope: it can't be installed for everybody
	wingetNoUpdate    = 0x8A15002B
	wingetInstalled   = 0x8A150061
	needsRestart      = 3010
	restarting        = 1641
)

func programFiles(name ...string) string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		dir = `C:\Program Files`
	}
	return filepath.Join(append([]string{dir}, name...)...)
}

func programData(name ...string) string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		dir = `C:\ProgramData`
	}
	return filepath.Join(append([]string{dir}, name...)...)
}

// newest is the last of the folders that fit, by the version in their names.
func newest(pattern string) string {
	all, _ := filepath.Glob(pattern)
	if len(all) == 0 {
		return ""
	}
	return slices.MaxFunc(all, func(a, b string) int { return compareVersions(packageVersion(a), packageVersion(b)) })
}

func wingetFile() string {
	arch := map[string]string{"arm64": "arm64", "386": "x86"}[runtime.GOARCH]
	if arch == "" {
		arch = "x64"
	}
	if dir := newest(programFiles("WindowsApps", "Microsoft.DesktopAppInstaller_*_"+arch+"__8wekyb3d8bbwe")); dir != "" {
		if f := filepath.Join(dir, "winget.exe"); exists(f) {
			return f
		}
	}
	return ""
}

// chocoFile is Chocolatey, unless a child put something with that name there: every account may add
// folders to ProgramData.
func chocoFile() string {
	f := programData("chocolatey", "bin", "choco.exe")
	if exists(f) && guardedProgram(f) && guardedProgram(programData("chocolatey", "choco.exe")) {
		return f
	}
	return ""
}

func unigetFile() string {
	for _, f := range []string{programFiles("UniGetUI", "uniget.exe"), programFiles("UniGetUI", "UniGetUI.exe")} {
		if exists(f) {
			return f
		}
	}
	return ""
}

func managerFile(id string) string {
	return map[string]func() string{"winget": wingetFile, "chocolatey": chocoFile, "unigetui": unigetFile}[id]()
}

var managerNames = map[string]string{"winget": "winget", "chocolatey": "Chocolatey", "unigetui": "UniGetUI"}

// tool runs a package manager. The service does it for everybody on the computer; with a token it
// runs as the person who is signed in.
func tool(limit time.Duration, as windows.Token, file string, args ...string) (out string, code uint32, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := exec.CommandContext(ctx, file, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW, Token: syscall.Token(as)}
	c.WaitDelay = 10 * time.Second
	c.Env = os.Environ()
	if as != 0 {
		if c.Env, err = as.Environ(false); err != nil {
			return "", 0, err
		}
	} else if strings.EqualFold(filepath.Base(file), "winget.exe") {
		// Started without its package, winget doesn't find the libraries that the package names.
		if lib := newest(programFiles("WindowsApps", "Microsoft.VCLibs.140.00.UWPDesktop_*_"+strings.Split(filepath.Base(filepath.Dir(file)), "_")[2]+"__8wekyb3d8bbwe")); lib != "" {
			c.Env = append(c.Env, "PATH="+lib+";"+os.Getenv("PATH"))
		}
	}
	b, err := c.CombinedOutput()
	out = strings.ToValidUTF8(string(b), "?")
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		return out, uint32(exit.ExitCode()), nil
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("%s didn't finish in %s", filepath.Base(file), limit)
	}
	return out, 0, err
}

func said(done string, out string, code uint32, err error, fine ...uint32) (string, error) {
	switch {
	case err != nil:
		return "", err
	case code == needsRestart || code == restarting:
		return done + "; it is complete after a restart", nil
	case code == 0 || slices.Contains(fine, code):
		return done, nil
	}
	return "", fmt.Errorf("%s (code %s)", lastLine(out), codeText(code))
}

func codeText(c uint32) string {
	if c > 0xffff {
		return fmt.Sprintf("0x%08X", c)
	}
	return fmt.Sprint(c)
}

func signedIn(s core.Seat) (windows.Token, error) {
	var t windows.Token
	if s.Account == "" {
		return 0, errors.New("this installs for one account only, and nobody is signed in to Windows")
	}
	return t, windows.WTSQueryUserToken(s.Session, &t)
}

func (h *host) Install(in core.Install) (string, error) {
	switch in.Source {
	case "file":
		return installFile(in)
	case "winget", "chocolatey", "unigetui":
		return h.change("install", in.Source, in.ID, in.Name, in.Seat)
	}
	return "", errors.New("Windows can't install from there")
}

func (h *host) UpdatePackage(manager, id string, s core.Seat) (string, error) {
	return h.change("update", manager, id, id, s)
}

func (h *host) UninstallPackage(manager, id string, s core.Seat) (string, error) {
	if own(id) {
		return "", errors.New("this app manages the computer and can't be removed that way")
	}
	return h.change("uninstall", manager, id, id, s)
}

func (h *host) change(what, manager, id, name string, s core.Seat) (string, error) {
	file := managerFile(manager)
	if file == "" {
		return "", errors.New(managerNames[manager] + " isn't installed on this computer")
	}
	done := map[string]string{"install": "Installed ", "update": "Updated ", "uninstall": "Removed "}[what] + name
	switch manager {
	case "winget":
		return winget(file, what, id, done, s)
	case "chocolatey":
		verb := map[string]string{"install": "install", "update": "upgrade", "uninstall": "uninstall"}[what]
		out, code, err := tool(installLimit, 0, file, verb, id, "-y", "--no-progress", "--no-color")
		return said(done, out, code, err)
	}
	via, id, ok := strings.Cut(id, "/")
	if !ok || via == "" || id == "" || id[0] == '-' {
		return "", errors.New("name the package manager too, such as npm/typescript")
	}
	out, code, err := h.uniget.run(installLimit, file, "package", what, "--manager", via, "--id", id, "--wait", "true")
	return said(done, out, code, err)
}

func winget(file, what, id, done string, s core.Seat) (string, error) {
	args := []string{map[string]string{"install": "install", "update": "upgrade", "uninstall": "uninstall"}[what], "--id", id, "--exact", "--silent", "--disable-interactivity", "--accept-source-agreements"}
	if what != "uninstall" {
		args = append(args, "--accept-package-agreements")
	}
	first := args
	if what == "install" {
		first = append(slices.Clone(args), "--scope", "machine")
	}
	out, code, err := tool(installLimit, 0, file, first...)
	if err != nil || code != wingetNoInstaller {
		return said(done, out, code, err, wingetNoUpdate, wingetInstalled)
	}
	// Some programs install into one account only: into the one that is in use.
	t, err := signedIn(s)
	if err != nil {
		return "", err
	}
	defer t.Close()
	env, err := t.Environ(false)
	if err != nil {
		return "", err
	}
	for _, e := range env {
		if k, v, _ := strings.Cut(e, "="); strings.EqualFold(k, "LOCALAPPDATA") {
			file = filepath.Join(v, `Microsoft\WindowsApps\winget.exe`)
		}
	}
	out, code, err = tool(installLimit, t, file, args...)
	return said(done+" for "+s.Name, out, code, err, wingetNoUpdate, wingetInstalled)
}

func installFile(in core.Install) (string, error) {
	done := "Installed " + in.Name
	switch ext := strings.ToLower(filepath.Ext(in.Path)); ext {
	case ".msix", ".appx", ".msixbundle", ".appxbundle":
		if _, err := powershell(installLimit, `Add-AppxProvisionedPackage -Online -SkipLicense -Regions all -PackagePath $env:THEMIS_ARG -ErrorAction Stop | Out-Null`, in.Path); err != nil {
			return "", err
		}
		return done + "; it appears at the next sign-in", nil
	case ".msi":
		return raw(done, system32("msiexec.exe"), `/i "`+in.Path+`" /qn /norestart `+in.Arguments)
	case ".exe":
		return raw(done, in.Path, in.Arguments)
	default:
		return "", errors.New("Windows can't install " + ext + " files")
	}
}

// raw starts an installer with a command line as a parent typed it; programs read quotes in their own ways.
func raw(done, file, args string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), installLimit)
	defer cancel()
	c := exec.CommandContext(ctx, file)
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + file + `" ` + args, HideWindow: true}
	b, err := c.CombinedOutput()
	if ctx.Err() != nil {
		return "", errors.New("the installer didn't finish in an hour; it may be asking something. Give it arguments that make it silent")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return said(done, "The installer failed. "+lastLine(string(b)), uint32(exit.ExitCode()), nil)
	}
	return said(done, "", 0, err)
}

func (h *host) Packages() (l core.Packages, _ error) {
	l.Packages = []core.Package{}
	own := map[string]bool{}
	add := func(id string, list func(file string) ([]core.Package, error)) {
		m := core.Manager{ID: id}
		if file := managerFile(id); file != "" {
			m.Installed = true
			p, err := list(file)
			if err != nil {
				m.Error = err.Error()
			}
			l.Packages, own[id] = append(l.Packages, p...), true
		}
		l.Managers = append(l.Managers, m)
	}
	add("winget", func(file string) ([]core.Package, error) {
		out, _, err := tool(listLimit, 0, file, "list", "--disable-interactivity", "--accept-source-agreements")
		if own["winget"] = true; err != nil {
			return nil, err
		}
		return wingetRows(out, true), nil
	})
	add("chocolatey", func(file string) ([]core.Package, error) {
		out, _, err := tool(listLimit, 0, file, "list", "--limit-output", "--no-color")
		if err != nil {
			return nil, err
		}
		updates, _, _ := tool(listLimit, 0, file, "outdated", "--limit-output", "--no-color")
		return newer(chocoRows(out), chocoRows(updates)), nil
	})
	add("unigetui", func(file string) ([]core.Package, error) {
		out, _, err := h.uniget.run(listLimit, file, "package", "installed")
		if err != nil {
			return nil, err
		}
		own["msstore"] = own["winget"]
		return unigetRows(out, own)
	})
	_, _ = h.Apps() // so that the ids of the apps are known
	l.Packages = sources(l.Packages, h.programs.entries(), chocoNotes(l.Packages))
	return l, nil
}

// chocoNotes are the entries under Installed apps of each Chocolatey package.
func chocoNotes(l []core.Package) map[string][]string {
	keys := map[string][]string{}
	for _, p := range l {
		if p.Manager != "chocolatey" {
			continue
		}
		at := programData("chocolatey", ".chocolatey", p.ID+"."+p.Version, ".registry")
		if !exists(at) { // the folder's name can have the version with another number of zeros
			all, _ := filepath.Glob(programData("chocolatey", ".chocolatey", p.ID+".[0-9]*", ".registry"))
			if len(all) == 0 {
				continue
			}
			at = all[len(all)-1]
		}
		if b, err := small(at, 4<<20); err == nil {
			keys[p.ID] = chocoKeys(b)
		}
	}
	return keys
}

func (h *host) FindPackages(manager, query string) ([]core.Package, error) {
	file := managerFile(manager)
	if file == "" {
		return nil, errors.New(managerNames[manager] + " isn't installed on this computer")
	}
	var l []core.Package
	switch manager {
	case "winget":
		out, _, err := tool(listLimit, 0, file, "search", "--query", query, "--count", "50", "--disable-interactivity", "--accept-source-agreements")
		if err != nil {
			return nil, err
		}
		l = wingetRows(out, false)
	case "chocolatey":
		out, _, err := tool(listLimit, 0, file, "search", query, "--limit-output", "--no-color", "--page-size=50", "--page=0", "--order-by-popularity")
		if err != nil {
			return nil, err
		}
		l = chocoRows(out)
	default:
		out, _, err := h.uniget.run(listLimit, file, "package", "search", "--query", query, "--max-results", "50")
		if err != nil {
			return nil, err
		}
		if l, err = unigetRows(out, nil); err != nil {
			return nil, err
		}
	}
	return append([]core.Package{}, l...), nil
}

// uniget is a UniGetUI of our own in the background, which its command line needs. One that a person
// opened can't be used: its key is in that person's account. The two are kept apart by the name of
// the pipe, which nobody can guess and take before.
type uniget struct {
	mu   sync.Mutex
	pipe string
	job  windows.Handle // closing it ends the program, also when this service ends
	busy int
	idle *time.Timer
}

const unigetIdle = 10 * time.Minute

func (u *uniget) run(limit time.Duration, file string, args ...string) (string, uint32, error) {
	u.mu.Lock()
	if err := u.wake(file); err != nil {
		u.mu.Unlock()
		return "", 0, err
	}
	u.busy++
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.busy--
		if u.idle != nil {
			u.idle.Stop()
		}
		u.idle = time.AfterFunc(unigetIdle, func() {
			u.mu.Lock()
			defer u.mu.Unlock()
			if u.busy == 0 {
				u.end()
			}
		})
	}()
	return tool(limit, 0, file, append(args, "--transport", "named-pipe", "--pipe-name", u.pipe)...)
}

func (u *uniget) end() {
	if u.job != 0 {
		_ = windows.CloseHandle(u.job)
		u.job = 0
	}
}

func (u *uniget) awake(file string) bool {
	out, _, err := tool(time.Minute, 0, file, "status", "--transport", "named-pipe", "--pipe-name", u.pipe)
	return err == nil && unigetRuns(out)
}

func (u *uniget) wake(file string) error {
	if u.pipe == "" {
		u.pipe = "UniGetUI." + rand.Text()
	}
	if u.job != 0 && (u.busy > 0 || u.awake(file)) {
		return nil
	}
	u.end()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	u.job = job
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE}}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		u.end()
		return err
	}
	c := exec.Command(filepath.Join(filepath.Dir(file), "UniGetUI.exe"), "--headless", "--ipc-api-transport", "named-pipe", "--ipc-api-pipe-name", u.pipe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := c.Start(); err != nil {
		u.end()
		return err
	}
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, p)
		_ = windows.CloseHandle(p)
	}
	if err != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
		u.end()
		return err
	}
	ended := make(chan struct{})
	go func() { _ = c.Wait(); close(ended) }()
	for late := time.Now().Add(2 * time.Minute); time.Now().Before(late); {
		select {
		case <-ended:
			u.end()
			return errors.New("UniGetUI ended right after its start in the background; update it, or do without it")
		case <-time.After(2 * time.Second):
		}
		if u.awake(file) {
			return nil
		}
	}
	u.end()
	return errors.New("UniGetUI didn't start in the background")
}

func (h *host) AddManager(id string) (string, error) {
	if managerFile(id) != "" {
		return managerNames[id] + " is installed already", nil
	}
	switch id {
	case "winget":
		if _, err := powershell(installLimit, `$ErrorActionPreference='Stop'; [Net.ServicePointManager]::SecurityProtocol=[Net.ServicePointManager]::SecurityProtocol -bor 3072; Install-PackageProvider -Name NuGet -Force | Out-Null; Install-Module -Name Microsoft.WinGet.Client -Force -Repository PSGallery -Scope AllUsers | Out-Null; Repair-WinGetPackageManager -AllUsers -Latest | Out-Null`, ""); err != nil {
			return "", err
		}
	case "chocolatey":
		if out, err := powershell(installLimit, `$ErrorActionPreference='Stop'; [Net.ServicePointManager]::SecurityProtocol=[Net.ServicePointManager]::SecurityProtocol -bor 3072; Invoke-Expression ((New-Object Net.WebClient).DownloadString('https://community.chocolatey.org/install.ps1'))`, ""); err != nil {
			return "", errors.New(lastLine(out + "\n" + err.Error()))
		}
	case "unigetui":
		var why error
		if file := wingetFile(); file != "" {
			// For everybody, or it would land in the system's own account.
			out, code, err := tool(installLimit, 0, file, "install", "--id", "Devolutions.UniGetUI", "--exact", "--source", "winget", "--silent", "--disable-interactivity", "--accept-source-agreements", "--accept-package-agreements", "--custom", "/ALLUSERS")
			_, why = said("", out, code, err, wingetInstalled)
		} else if file := chocoFile(); file != "" {
			out, code, err := tool(installLimit, 0, file, "install", "unigetui", "-y", "--no-progress", "--no-color")
			_, why = said("", out, code, err)
		} else {
			why = errors.New("install winget or Chocolatey first")
		}
		if why != nil {
			return "", why
		}
	}
	if managerFile(id) == "" {
		return "", errors.New(managerNames[id] + " was set up, but it isn't where it should be")
	}
	return "Installed " + managerNames[id], nil
}

// --- Terminal ---------------------------------------------------------------------------------------------

type console struct {
	*conpty.ConPty
	once sync.Once
}

func (c *console) Line() bool { return false }

// Close ends the shell with everything that it started and that listens to its console.
func (c *console) Close() (err error) {
	c.once.Do(func() { err = c.ConPty.Close() }) // a second time would close handles that aren't its own any more
	return err
}

// Shell is PowerShell as the system, which may do everything on this computer.
func (h *host) Shell(cols, rows int, prompt string) (core.Shell, error) {
	if !conpty.IsConPtyAvailable() {
		return nil, errors.New("a terminal needs Windows 10 version 1809 or later")
	}
	pty, err := conpty.Start(`"`+system32(`WindowsPowerShell\v1.0\powershell.exe`)+`" -NoLogo -NoExit -ExecutionPolicy Bypass -EncodedCommand `+encoded(promptScript(prompt)), conpty.ConPtyDimensions(cols, rows), conpty.ConPtyWorkDir(filepath.VolumeName(system32(""))+`\`))
	if err != nil {
		return nil, err
	}
	c := &console{ConPty: pty}
	// The output stays open when the shell itself ends.
	go func() {
		_, _ = c.Wait(context.Background())
		time.Sleep(200 * time.Millisecond)
		_ = c.Close()
	}()
	return c, nil
}
