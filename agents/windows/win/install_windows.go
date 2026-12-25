package win

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/Cerothen/themis/agents/windows/core"
)

const (
	setupFile    = "setup.json"
	uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\` + serviceName
	safeBoot     = `SYSTEM\CurrentControlSet\Control\SafeBoot\`
)

func newLogger(h slog.Handler) *slog.Logger { return slog.New(h) }

func installDir() string { return filepath.Join(os.Getenv("ProgramFiles"), Product) }

// Installed reports whether this very program is the installed one.
func Installed() bool {
	self, err := os.Executable()
	return err == nil && strings.EqualFold(self, filepath.Join(installDir(), exeName))
}

// Elevated reports whether this process has an administrator's rights.
func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// Elevate starts this program again with an administrator's rights; Windows asks for them.
func Elevate(args string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	err = windows.ShellExecute(0, ptr("runas"), ptr(self), ptr(args), ptr(filepath.Dir(self)), windows.SW_SHOWNORMAL)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return errors.New("an administrator has to allow it")
	}
	return err
}

// Say shows a message; Ask one with Yes and No.
func Say(text string)      { box(text, 0x40) }
func Complain(text string) { box(text, 0x10) }
func Ask(text string) bool { return box(text, 0x24) == 6 }

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

// private makes a folder that only Windows and administrators can open. Every account may create
// folders in ProgramData, so one that is there already isn't trusted unless it is ours.
func private(dir string) error {
	if sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION); err == nil {
		if owner, _, err := sd.Owner(); err != nil || !owner.IsWellKnown(windows.WinLocalSystemSid) && !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
		}
	}
	sd, err := windows.SecurityDescriptorFromString("O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	if err := windows.CreateDirectory(ptr(dir), sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	// Somebody may have been quicker than CreateDirectory.
	if now, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION); err != nil {
		return err
	} else if owner, _, err := now.Owner(); err != nil || !owner.IsWellKnown(windows.WinLocalSystemSid) && !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		return errors.New("the folder " + dir + " belongs to somebody else; remove it and try again")
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

// Install puts this program on the computer and starts it. Without settings the pages ask for them.
func Install(s *core.Settings) error {
	if v := windows.RtlGetVersion(); v.MajorVersion < 10 {
		return errors.New("this needs Windows 10 or later")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := installDir()
	exe := filepath.Join(dir, exeName)
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if err := stopService(m); err != nil {
		return err
	}
	if err := private(StateDir()); err != nil {
		return err
	}
	if s != nil {
		b, err := json.Marshal(s)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(StateDir(), setupFile), b, 0o600); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { // Program Files hands its own rights down
		return err
	}
	for try := 0; ; try++ { // a helper may need a moment to end
		if err = copyFile(self, exe); err == nil || try == 20 {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	for _, f := range []string{exe + ".old", exe + ".bad", filepath.Join(StateDir(), "starts"), filepath.Join(StateDir(), "refused")} { // of updates
		_ = os.Remove(f)
	}
	if der, _ := signature(self); der != nil {
		if err := trustCert(der); err != nil {
			return err
		}
	}
	if err := register(m, exe); err != nil {
		return err
	}
	return nil
}

func register(m *mgr.Mgr, exe string) error {
	const about = "Applies the family's rules for this computer."
	v, err := m.OpenService(serviceName)
	if err != nil {
		v, err = m.CreateService(serviceName, exe, mgr.Config{DisplayName: Product, Description: about, StartType: mgr.StartAutomatic, ErrorControl: mgr.ErrorNormal}, "service")
		if err != nil {
			return err
		}
	}
	defer v.Close()
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: time.Second}
	later := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 10 * time.Second}
	if err := v.SetRecoveryActions([]mgr.RecoveryAction{again, again, later}, 3600); err != nil {
		return err
	}
	_ = v.SetRecoveryActionsOnNonCrashFailures(true)      // updates only take over later without it
	for _, mode := range []string{"Minimal", "Network"} { // safe mode
		k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, safeBoot+mode+`\`+serviceName, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = k.SetStringValue("", "Service")
		_ = k.Close()
		if err != nil {
			return err
		}
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range map[string]string{"DisplayName": Product, "DisplayVersion": core.Version, "Publisher": Product, "DisplayIcon": exe, "InstallLocation": filepath.Dir(exe), "UninstallString": `"` + exe + `" uninstall`} {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	if err := errors.Join(k.SetDWordValue("NoModify", 1), k.SetDWordValue("NoRepair", 1)); err != nil {
		return err
	}
	// Without the entry the icon beside the clock still opens the pages.
	_, _ = powershell(time.Minute, `$s = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $env:ProgramData 'Microsoft\Windows\Start Menu\Programs\`+Product+`.lnk')); $s.TargetPath = $env:THEMIS_ARG; $s.Save()`, exe)
	return v.Start()
}

func stopService(m *mgr.Mgr) error {
	v, err := m.OpenService(serviceName)
	if err != nil {
		return nil // there is none yet
	}
	defer v.Close()
	st, err := v.Control(svc.Stop)
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	for until := time.Now().Add(40 * time.Second); err == nil && st.State != svc.Stopped; {
		if time.Now().After(until) {
			return errors.New("the service didn't stop")
		}
		time.Sleep(300 * time.Millisecond)
		st, err = v.Query()
	}
	return nil
}

// WebView gets the runtime that shows the pages from Microsoft, on a computer without one.
func WebView() error {
	if webView() > 0 {
		return nil
	}
	c := &http.Client{Timeout: 3 * time.Minute}
	r, err := c.Get("https://go.microsoft.com/fwlink/p/?LinkId=2124703")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	dir, err := os.MkdirTemp(StateDir(), "webview") // where nobody else can change the file
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "setup.exe")
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(r.Body, 64<<20))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if _, name := signature(file); r.StatusCode != http.StatusOK || name != "Microsoft Corporation" || !trusted(file) {
		return errors.New("the download from Microsoft is damaged")
	}
	if _, err := run(10*time.Minute, nil, file, "/silent", "/install"); err != nil {
		return err
	}
	if webView() == 0 {
		return errors.New("it isn't there after the installation")
	}
	return nil
}

// --- Removing ----------------------------------------------------------------------------------------------

// leave starts a copy of this program that removes everything, as a program can't delete itself.
func leave() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return err
	}
	copied, err := os.MkdirTemp(filepath.Join(dir, "Temp"), strings.ToLower(Product)+"-")
	if err != nil {
		return err
	}
	file := filepath.Join(copied, "remove.exe")
	if err := copyFile(self, file); err != nil {
		return err
	}
	var pi windows.ProcessInformation
	si := &windows.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	if err := windows.CreateProcess(ptr(file), ptr(`"`+file+`" remove`), nil, nil, false, windows.DETACHED_PROCESS|windows.CREATE_BREAKAWAY_FROM_JOB, nil, ptr(copied), si, &pi); err != nil {
		// Not allowed to leave a job, or in none that knows it.
		if err := windows.CreateProcess(ptr(file), ptr(`"`+file+`" remove`), nil, nil, false, windows.DETACHED_PROCESS, nil, ptr(copied), si, &pi); err != nil {
			return err
		}
	}
	_ = windows.CloseHandle(pi.Thread)
	return windows.CloseHandle(pi.Process)
}

func (h *host) Remove() error { return leave() }

// Uninstall is what Installed apps starts.
func Uninstall() error { return leave() }

// Remove runs from the copy: it ends the service, undoes every change and deletes the files.
func Remove() error {
	var errs []error
	if m, err := mgr.Connect(); err != nil {
		errs = append(errs, err)
	} else {
		errs = append(errs, stopService(m))
		if v, err := m.OpenService(serviceName); err == nil {
			errs = append(errs, v.Delete())
			_ = v.Close()
		}
		_ = m.Disconnect()
	}
	dir, state := installDir(), StateDir()
	out := logFile(state)
	log := slog.New(slog.NewTextHandler(out, nil))
	if err := newWeb(state, log).lift(); err != nil {
		log.Error("could not undo everything", "err", err)
		errs = append(errs, err)
	}
	if der, _ := signature(filepath.Join(dir, exeName)); der != nil {
		distrustCert(der)
	}
	for _, mode := range []string{"Minimal", "Network"} {
		_ = registry.DeleteKey(registry.LOCAL_MACHINE, safeBoot+mode+`\`+serviceName)
	}
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey)
	_ = os.Remove(filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`, Product+".lnk"))
	for try := 0; try < 40 && exists(dir); try++ {
		if os.RemoveAll(dir) != nil {
			time.Sleep(250 * time.Millisecond)
		}
	}
	for _, home := range profiles() { // what the pages kept
		_ = os.RemoveAll(filepath.Join(home, `AppData\Local`, Product))
	}
	if c, ok := out.(io.Closer); ok {
		_ = c.Close()
	}
	if errors.Join(errs...) == nil { // otherwise the list of what to undo is still needed
		_ = os.RemoveAll(state)
	}
	if self, err := os.Executable(); err == nil {
		for _, f := range []string{self, filepath.Dir(self)} { // at the next restart
			_ = windows.MoveFileEx(ptr(f), nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
		}
	}
	return errors.Join(errs...)
}

// Console connects a program without a window to the command window it was typed in.
func Console() {
	const parent = ^uintptr(0)
	if call(kernel32.NewProc("AttachConsole"), parent) == 0 {
		return
	}
	if h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil && h != 0 {
		os.Stdout = os.NewFile(uintptr(h), "stdout")
		os.Stderr = os.Stdout
	}
}
