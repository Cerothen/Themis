package win

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// programs knows what is installed and what each file is. Reading version details and signatures
// is slow, so both are kept until a file changes.
type programs struct {
	windir string
	self   string

	mu    sync.Mutex
	files map[string]known
	store map[string]stored // by package family
	icons map[string]string // app id to the file its picture is in
	open  map[string]launch
	at    map[string]string // app id to its path
}

type known struct {
	app  core.App
	size int64
	mod  time.Time
}

type stored struct {
	label, version, start, logo string
	system                      bool
}

func newPrograms(self string) *programs {
	dir, _ := windows.GetSystemWindowsDirectory()
	return &programs{windir: slashes(dir), self: slashes(self), files: map[string]known{}, store: map[string]stored{}, icons: map[string]string{}, open: map[string]launch{}, at: map[string]string{}}
}

// describe says what a program file is.
func (p *programs) describe(file string) core.App {
	at := slashes(file)
	st, err := os.Stat(file)
	p.mu.Lock()
	k, ok := p.files[at]
	p.mu.Unlock()
	if ok && err == nil && k.size == st.Size() && k.mod.Equal(st.ModTime()) {
		return k.app
	}
	name := base(file)
	system := isSystem(at, p.windir)
	if system { // there are folders in Windows that a child can write to
		if yes, _ := childCanChange(file); yes {
			system = false
		}
	}
	x := core.App{App: rules.App{Keys: []string{name}, Path: at, System: system}, Label: strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))}
	v := versionStrings(file, "OriginalFilename", "FileDescription", "ProductVersion")
	if o := strings.TrimSuffix(strings.ToLower(v["OriginalFilename"]), ".mui"); o != "" && o != name {
		if !strings.HasSuffix(o, ".exe") {
			o += ".exe"
		}
		if o != name {
			x.Keys = append(x.Keys, o)
		}
	}
	if s := strings.TrimSpace(v["FileDescription"]); s != "" {
		x.Label = s
	}
	x.Version = strings.TrimSpace(v["ProductVersion"])
	if !x.System {
		// Only a signature that holds counts, or anybody could borrow a name.
		if _, s := signature(file); s != "" && trusted(file) {
			x.Publisher = strings.ToLower(s)
		}
	}
	x.Essential = at == p.self || essential[name] && (x.System || name == "msedgewebview2.exe" && strings.Contains(at, "/microsoft/edgewebview/"))
	if at == p.self {
		x.Keys = []string{core.Self}
	}
	if err == nil {
		p.mu.Lock()
		if len(p.files) > 5000 {
			clear(p.files)
		}
		p.files[at] = known{x, st.Size(), st.ModTime()}
		p.mu.Unlock()
	}
	return x
}

// running is what a process runs, with the account it runs in.
func (p *programs) running(pid uint32) (x core.App, user string, err error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return x, "", err
	}
	defer windows.CloseHandle(h)
	file, err := processPath(h)
	if err != nil {
		return x, "", err
	}
	x = p.describe(file)
	if f := processFamily(h); f != "" {
		p.mu.Lock()
		s := p.store[strings.ToLower(f)]
		p.mu.Unlock()
		// The family names the app; its file is often called just "app.exe".
		x.Keys = append([]string{strings.ToLower(f)}, x.Keys...)
		// Where its file is decides whether it came with Windows, not the account's own list of Store
		// apps, which a child can change.
		if s.label != "" {
			x.Label = s.label
		}
	}
	user, err = processUser(h)
	return x, user, err
}

// installed lists the programs in the Start menu, the Store apps of every account, and the folders of
// the programs under Installed apps.
func (p *programs) installed(names func([]string) map[string]string) ([]core.App, error) {
	seen := map[string]core.App{}
	add := func(x core.App, l launch, icon string) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if _, ok := seen[x.ID()]; ok {
			return
		}
		seen[x.ID()] = x
		p.open[x.ID()], p.icons[x.ID()], p.at[x.ID()] = l, icon, x.Path
	}
	dirs := []string{filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`)}
	for _, home := range profiles() {
		dirs = append(dirs, filepath.Join(home, `AppData\Roaming\Microsoft\Windows\Start Menu\Programs`), filepath.Join(home, "Desktop"))
	}
	public := os.Getenv("PUBLIC")
	if public != "" {
		dirs = append(dirs, filepath.Join(public, "Desktop"))
	}
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(file), ".lnk") {
				return nil
			}
			b, err := small(file, 1<<20)
			if err != nil {
				return nil
			}
			target := shortcut(b)
			if !strings.EqualFold(filepath.Ext(target), ".exe") || !onDrive(target) {
				return nil
			}
			if _, err := os.Stat(target); err != nil {
				return nil
			}
			label := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
			if low := strings.ToLower(label + " " + filepath.Base(target)); strings.Contains(low, "uninst") || strings.Contains(low, "unins0") {
				return nil
			}
			x := p.describe(target)
			x.Label, x.Launchable = label, true
			add(x, launch{File: file}, target)
			return nil
		})
	}
	for _, s := range p.packages(names) {
		add(s.app, launch{File: s.start, Store: true}, s.logo)
	}
	// What Windows lists under Installed apps, each with all of its folder: a program is often more
	// than the one file its Start menu entry opens.
	for _, u := range uninstallers() {
		dir := u.folder(p.windir)
		if u.name == "" || u.hidden || dir == "" || own(u.key) {
			continue
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		icon, _, _ := strings.Cut(strings.Trim(u.icon, `"`), ",")
		add(core.App{App: rules.App{Keys: []string{dir + `\*`}, Path: slashes(dir) + "/*"}, Label: u.name, Version: u.version}, launch{}, strings.Trim(icon, `"`))
	}
	out := make([]core.App, 0, len(seen))
	for _, x := range seen {
		if x.ID() != core.Self {
			out = append(out, x)
		}
	}
	return out, nil
}

type storePackage struct {
	app         core.App
	start, logo string
}

// packages reads the Store apps from the registry of the accounts whose settings are loaded, and
// their manifests.
func (p *programs) packages(names func([]string) map[string]string) (out []storePackage) {
	const where = `Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	roots := map[string]string{} // full name to folder
	users, _ := registry.USERS.ReadSubKeyNames(-1)
	for _, u := range users {
		if !strings.HasSuffix(u, "_Classes") {
			continue
		}
		k, err := registry.OpenKey(registry.USERS, u+`\`+where, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		list, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, full := range list {
			if roots[full] != "" || family(full) == "" {
				continue
			}
			if e, err := registry.OpenKey(registry.USERS, u+`\`+where+`\`+full, registry.QUERY_VALUE); err == nil {
				roots[full], _, _ = e.GetStringValue("PackageRootFolder")
				_ = e.Close()
			}
		}
	}
	type entry struct {
		full, root string
		app        storeApp
	}
	var entries []entry
	var ask []string
	for full, root := range roots {
		if !onDrive(root) {
			continue
		}
		b, err := small(filepath.Join(root, "AppxManifest.xml"), 8<<20)
		if err != nil {
			continue
		}
		apps, err := storeApps(b)
		if err != nil {
			continue
		}
		for _, a := range apps {
			entries = append(entries, entry{full, root, a})
			if r := resource(full, a.name); r != "" {
				ask = append(ask, r)
			}
		}
	}
	told := map[string]string{}
	if names != nil && len(ask) > 0 {
		told = names(ask)
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.full, b.full) })
	store := map[string]stored{}
	for _, e := range entries {
		f := family(e.full)
		id := strings.ToLower(f)
		label := e.app.name
		if r := resource(e.full, label); r != "" {
			if label = told[r]; label == "" {
				label = plainName(e.full)
			}
		}
		system := isSystem(slashes(e.root), p.windir)
		version := strings.Split(e.full, "_")[1]
		logo := bestLogo(e.root, e.app.logo)
		if s, ok := store[id]; !ok || s.start == "" {
			store[id] = stored{label, version, "", logo, system}
		}
		if e.app.hidden {
			continue
		}
		if s := store[id]; s.start == "" {
			s.start, s.label, s.logo = f+"!"+e.app.id, label, logo
			store[id] = s
			out = append(out, storePackage{core.App{App: rules.App{Keys: []string{id}, Path: slashes(e.root), System: system}, Label: label, Version: version, Launchable: true}, s.start, logo})
		}
	}
	p.mu.Lock()
	p.store = store
	p.mu.Unlock()
	return out
}

// bestLogo is the picture for a manifest's logo: the manifest names one that exists only in sizes.
func bestLogo(root, logo string) string {
	if logo == "" {
		return ""
	}
	file := filepath.Join(root, logo)
	ext := filepath.Ext(file)
	all, _ := filepath.Glob(strings.TrimSuffix(file, ext) + ".*" + ext)
	best, points := "", -1
	for _, f := range all {
		n := 0
		for want, more := range map[string]int{"targetsize-48": 5, "targetsize-64": 4, "scale-200": 3, "targetsize-96": 2, "scale-100": 1, "unplated": 1, "contrast": -9} {
			if strings.Contains(strings.ToLower(f), want) {
				n += more
			}
		}
		if n > points {
			best, points = f, n
		}
	}
	if best == "" {
		if _, err := os.Stat(file); err == nil {
			return file
		}
	}
	return best
}

// profiles are the home folders of the people who use the computer.
func profiles() (out []string) {
	const list = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, list, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, sid := range names {
		if !strings.HasPrefix(sid, "S-1-5-21-") && !strings.HasPrefix(sid, "S-1-12-1-") {
			continue
		}
		if e, err := registry.OpenKey(registry.LOCAL_MACHINE, list+`\`+sid, registry.QUERY_VALUE); err == nil {
			if dir, _, err := e.GetStringValue("ProfileImagePath"); err == nil {
				if dir, err = registry.ExpandString(dir); err == nil {
					out = append(out, dir)
				}
			}
			_ = e.Close()
		}
	}
	return out
}

func (p *programs) launch(id string) (launch, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, ok := p.open[id]
	return l, ok
}

// icon is an app's picture as PNG.
func (p *programs) icon(id string) []byte {
	p.mu.Lock()
	file := p.icons[id]
	p.mu.Unlock()
	if !onDrive(file) {
		return nil
	}
	if strings.EqualFold(filepath.Ext(file), ".png") {
		b, err := small(file, 64<<10)
		if err != nil {
			return nil
		}
		return b
	}
	var big uintptr
	const size = 48
	if u32("PrivateExtractIconsW", uintptr(unsafe.Pointer(ptr(file))), 0, size, size, uintptr(unsafe.Pointer(&big)), 0, 1, 0) != 1 || big == 0 {
		return nil
	}
	defer u32("DestroyIcon", big)
	return iconPNG(big, size)
}

func iconPNG(icon uintptr, size int) []byte {
	screen := u32("GetDC", 0)
	defer u32("ReleaseDC", 0, screen)
	dc := call(gdi32.NewProc("CreateCompatibleDC"), screen)
	defer call(gdi32.NewProc("DeleteDC"), dc)
	head := bitmapHead{size: 40, w: int32(size), h: -int32(size), planes: 1, bits: 32}
	var px unsafe.Pointer
	bmp := call(gdi32.NewProc("CreateDIBSection"), dc, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&px)), 0, 0)
	if bmp == 0 || px == nil {
		return nil
	}
	defer call(gdi32.NewProc("DeleteObject"), bmp)
	old := call(gdi32.NewProc("SelectObject"), dc, bmp)
	defer call(gdi32.NewProc("SelectObject"), dc, old)
	u32("DrawIconEx", dc, 0, 0, icon, uintptr(size), uintptr(size), 0, 0, 3)
	call(gdi32.NewProc("GdiFlush"))
	src := unsafe.Slice((*byte)(px), size*size*4)
	m := image.NewNRGBA(image.Rect(0, 0, size, size))
	clear := true
	for i := 3; i < len(src); i += 4 {
		clear = clear && src[i] == 0
	}
	for i := 0; i < len(src); i += 4 {
		a := src[i+3]
		if clear && src[i]|src[i+1]|src[i+2] != 0 { // an old icon without transparency
			a = 255
		}
		m.Pix[i+3] = a
		if a != 0 {
			for c := range 3 { // Windows multiplied the colours already
				m.Pix[i+c] = byte(min(int(src[i+2-c])*255/int(a), 255))
			}
		}
	}
	var b bytes.Buffer
	if png.Encode(&b, m) != nil {
		return nil
	}
	return b.Bytes()
}

// --- Removing -----------------------------------------------------------------------------------------------

func uninstallers() (out []uninstaller) {
	const list = `Microsoft\Windows\CurrentVersion\Uninstall`
	read := func(root registry.Key, at string) {
		k, err := registry.OpenKey(root, at, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			return
		}
		defer k.Close()
		names, _ := k.ReadSubKeyNames(-1)
		for _, n := range names {
			e, err := registry.OpenKey(root, at+`\`+n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			s := func(v string) string { t, _, _ := e.GetStringValue(v); return t }
			msi, _, _ := e.GetIntegerValue("WindowsInstaller")
			part, _, _ := e.GetIntegerValue("SystemComponent")
			out = append(out, uninstaller{key: n, name: s("DisplayName"), version: s("DisplayVersion"), dir: s("InstallLocation"), icon: s("DisplayIcon"), quiet: s("QuietUninstallString"), plain: s("UninstallString"), msi: msi == 1,
				hidden: part == 1 || s("ParentKeyName") != "" || strings.Contains(s("ReleaseType"), "Update")})
			_ = e.Close()
		}
	}
	read(registry.LOCAL_MACHINE, `SOFTWARE\`+list)
	read(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\`+list)
	// Programs that one account installed for itself; these can't be removed from the service.
	users, _ := registry.USERS.ReadSubKeyNames(-1)
	for _, u := range users {
		if !strings.HasSuffix(u, "_Classes") {
			own := len(out)
			read(registry.USERS, u+`\Software\`+list)
			for i := range out[own:] {
				out[own+i].quiet, out[own+i].msi = "", false
			}
		}
	}
	return out
}

// entries are the programs under Installed apps and the apps of the Store, with their ids in the
// list that installed made last.
func (p *programs) entries() (out []entry) {
	var list []uninstaller
	seen := map[string]bool{}
	for _, u := range uninstallers() {
		// Without a way to remove it, Windows doesn't show an entry either.
		if id := u.key + "\n" + u.name; u.name != "" && !u.hidden && !own(u.key) && (u.msi || u.plain != "" || u.quiet != "") && !seen[id] {
			seen[id] = true
			list = append(list, u)
		}
	}
	apps := map[string][]string{}
	p.mu.Lock()
	for id, at := range p.at {
		if p.open[id].Store {
			out = append(out, entry{key: id, name: p.store[id].label, version: p.store[id].version, store: true, apps: []string{id}})
		} else if u := owner(list, at); u != nil {
			apps[u.key+"\n"+u.name] = append(apps[u.key+"\n"+u.name], id)
		}
	}
	p.mu.Unlock()
	for _, u := range list {
		ids := apps[u.key+"\n"+u.name]
		slices.Sort(ids)
		out = append(out, entry{key: u.key, name: u.name, version: u.version, apps: ids})
	}
	return out
}

// uninstall removes a program without questions, or says why that can't be done.
func (p *programs) uninstall(id string) (string, error) {
	p.mu.Lock()
	at, isStore := p.at[id], p.open[id].Store
	label := p.store[id].label
	p.mu.Unlock()
	if isStore {
		if _, err := powershell(5*time.Minute, `Get-AppxPackage -AllUsers | Where-Object { $_.PackageFamilyName -eq $env:THEMIS_ARG } | Remove-AppxPackage -AllUsers -ErrorAction Stop`, id); err != nil {
			return "", err
		}
		return "Removed " + label, nil
	}
	list := uninstallers()
	var u *uninstaller
	if key, ok := strings.CutPrefix(id, arp); ok {
		if own(key) {
			return "", errors.New("this app manages the computer and can't be removed that way")
		}
		if i := slices.IndexFunc(list, func(u uninstaller) bool { return u.key == key && u.name != "" }); i >= 0 {
			u = &list[i]
		}
	} else if at == "" {
		return "", errors.New("this program isn't in the Start menu, so it isn't known where it is")
	} else {
		u = owner(list, at)
	}
	if u == nil {
		return "", errors.New("Windows has no entry for removing it (it may belong to one account only)")
	}
	line := u.command()
	if line == "" {
		return "", fmt.Errorf("%s asks questions when it is removed; do that on the computer, under Installed apps", u.name)
	}
	if err := mayStart(line); err != nil {
		return "", err
	}
	cmd := exec.Command(system32("cmd.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `/s /c "` + line + `"`, HideWindow: true}
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		var code *exec.ExitError
		if errors.As(err, &code) && (code.ExitCode() == 3010 || code.ExitCode() == 1641) {
			return "Removed " + u.name + "; it is gone completely after a restart", nil
		}
		if err != nil {
			return "", fmt.Errorf("its uninstaller failed: %w", err)
		}
		return "Removed " + u.name, nil
	case <-time.After(10 * time.Minute):
		return "", errors.New("its uninstaller didn't finish in 10 minutes")
	}
}
