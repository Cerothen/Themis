package win

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"path"
	"strings"
	"unicode/utf16"
)

// slashes is a path the way rules see it.
func slashes(p string) string {
	p = strings.TrimPrefix(strings.TrimPrefix(p, `\\?\`), `\??\`)
	return strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
}

// Folders under Windows that every account can write to: programs there aren't Windows' own.
var writable = []string{"/temp/", "/tasks/", "/tracing/", "/debug/", "/registration/crmlog/", "/system32/tasks/", "/system32/spool/", "/system32/fxstmp/", "/system32/com/dmp/",
	"/system32/microsoft/crypto/rsa/machinekeys/", "/syswow64/tasks/", "/syswow64/fxstmp/", "/syswow64/com/dmp/", "/servicing/packages/"}

// isSystem reports whether a program came with Windows. Both paths in the form of slashes.
func isSystem(file, windir string) bool {
	rest, ok := strings.CutPrefix(file, strings.TrimSuffix(windir, "/"))
	if !ok || !strings.HasPrefix(rest, "/") {
		return false
	}
	for _, w := range writable {
		if strings.HasPrefix(rest, w) {
			return false
		}
	}
	return true
}

// Without these Windows itself doesn't work, or a child can't sign in, call for help or use a
// screen reader. They only count when they are Windows' own.
var essential = map[string]bool{}

// tools are the programs windows.block_tools closes.
var tools = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`explorer dwm csrss winlogon wininit logonui lockapp sihost ctfmon taskhostw runtimebroker shellexperiencehost startmenuexperiencehost searchhost searchapp
		searchui searchindexer textinputhost applicationframehost shellhost systemsettingsbroker securityhealthsystray securityhealthhost conhost dllhost svchost fontdrvhost userinit rundll32
		werfault werfaultsecure osk narrator magnify utilman atbroker sethc consent credentialuibroker credwiz useroobebroker smartscreen backgroundtaskhost backgroundtransferhost
		msedgewebview2 crossdeviceresume widgets widgetservice audiodg wudfhost spoolsv splwow64 printisolationhost lsass services smss unsecapp wmiprvse tabtip inputpersonalization
		eyecontrol voiceaccess livecaptions gamebarpresencewriter compattelrunner microsoft.aad.brokerplugin pickerhost filepicker openwith dataexchangehost easeofaccessdialog
		displayswitch presentationhost rdpclip fsquirt devicepairingwizard wlrmdr slui musnotification musnotificationux musnotifyicon mousocoreworker`) {
		essential[n+".exe"] = true
	}
	for _, n := range strings.Fields(`cmd powershell powershell_ise pwsh windowsterminal openconsole wt wscript cscript mshta regedit regedt32 reg mmc msconfig wmic bash wsl`) {
		tools[n+".exe"] = true
	}
}

// --- Shortcuts --------------------------------------------------------------------------------------

// shortcut reads the program a .lnk file starts, or "" for anything else ([MS-SHLLINK]).
func shortcut(b []byte) string {
	if len(b) < 0x4c || binary.LittleEndian.Uint32(b) != 0x4c {
		return ""
	}
	flags, at := binary.LittleEndian.Uint32(b[0x14:]), 0x4c
	if flags&1 != 0 { // the list of ids
		if at+2 > len(b) {
			return ""
		}
		at += 2 + int(binary.LittleEndian.Uint16(b[at:]))
	}
	if flags&2 == 0 || at+0x1c > len(b) { // LinkInfo
		return ""
	}
	info := b[at:]
	if n := int(binary.LittleEndian.Uint32(info)); n < 0x1c || n > len(info) {
		return ""
	} else {
		info = info[:n]
	}
	if binary.LittleEndian.Uint32(info[8:])&1 == 0 { // on a network drive
		return ""
	}
	if binary.LittleEndian.Uint32(info[4:]) >= 0x24 && len(info) >= 0x20 {
		if o := int(binary.LittleEndian.Uint32(info[0x1c:])); o > 0 && o < len(info) {
			var w []uint16
			for ; o+1 < len(info); o += 2 {
				c := binary.LittleEndian.Uint16(info[o:])
				if c == 0 {
					return string(utf16.Decode(w))
				}
				w = append(w, c)
			}
		}
	}
	if o := int(binary.LittleEndian.Uint32(info[0x10:])); o > 0 && o < len(info) {
		s, _, _ := bytes.Cut(info[o:], []byte{0})
		return string(s)
	}
	return ""
}

// --- Store apps -------------------------------------------------------------------------------------

// family is the package family name in a full name ("Name_1.2.3.4_x64__hash" to "Name_hash").
func family(full string) string {
	p := strings.Split(full, "_")
	if len(p) != 5 {
		return ""
	}
	return p[0] + "_" + p[4]
}

type storeApp struct {
	id, name, logo string // name may be "ms-resource:…"
	hidden         bool
}

type manifest struct {
	Properties struct {
		DisplayName string
		Framework   string
	}
	Applications struct {
		Application []struct {
			ID             string `xml:"Id,attr"`
			VisualElements struct {
				DisplayName  string `xml:"DisplayName,attr"`
				AppListEntry string `xml:"AppListEntry,attr"`
				Logo         string `xml:"Square44x44Logo,attr"`
			}
		}
	}
}

// storeApps are the apps in an AppxManifest.xml.
func storeApps(b []byte) ([]storeApp, error) {
	var m manifest
	if err := xml.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.Properties.Framework == "true" {
		return nil, errors.New("not an app")
	}
	var out []storeApp
	for _, a := range m.Applications.Application {
		v := a.VisualElements
		name := v.DisplayName
		if name == "" {
			name = m.Properties.DisplayName
		}
		out = append(out, storeApp{id: a.ID, name: name, logo: v.Logo, hidden: v.AppListEntry == "none" || v.Logo == ""})
	}
	return out, nil
}

// resource turns "ms-resource:Key" into what SHLoadIndirectString understands.
func resource(full, text string) string {
	key, ok := strings.CutPrefix(text, "ms-resource:")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(full, "_")
	switch {
	case strings.HasPrefix(key, "//"):
	case strings.HasPrefix(key, "/"):
		key = "//" + name + key
	case strings.Contains(key, "/"):
		key = "//" + name + "/" + key
	default:
		key = "//" + name + "/Resources/" + key
	}
	return "@{" + full + "?ms-resource:" + key + "}"
}

// plainName is a readable name for a package whose own can't be found ("Microsoft.MinecraftUWP").
func plainName(full string) string {
	name, _, _ := strings.Cut(full, "_")
	if i := strings.LastIndex(name, "."); i >= 0 && i < len(name)-1 {
		name = name[i+1:]
	}
	return name
}

// --- Removing programs --------------------------------------------------------------------------------

// uninstaller is an entry under Installed apps.
type uninstaller struct {
	key, name, version, dir, icon, quiet, plain string
	msi, hidden                                 bool
}

// owner finds the entry a program belongs to. The longest folder wins, so that a launcher's
// folder doesn't claim a game with an entry of its own.
func owner(list []uninstaller, file string) *uninstaller {
	var best *uninstaller
	n := 0
	for i := range list {
		u := &list[i]
		icon, _, _ := strings.Cut(strings.Trim(slashes(u.icon), `"`), ",")
		if strings.Trim(icon, `"`) == file && file != "" {
			return u
		}
		if d := strings.TrimSuffix(slashes(strings.Trim(u.dir, `"`)), "/"); len(d) > max(n, 3) && strings.HasPrefix(file, d+"/") {
			best, n = u, len(d)
		}
	}
	return best
}

// folder is where the program lives, or "" when its entry doesn't say or names a folder that is
// shared with others: a drive, Program Files itself, a home folder's app data, Windows.
func (u *uninstaller) folder(windir string) string {
	dir := strings.Trim(strings.TrimSpace(u.dir), `"`)
	if dir == "" {
		icon, _, _ := strings.Cut(strings.Trim(strings.TrimSpace(u.icon), `"`), ",")
		icon = strings.Trim(icon, `"`)
		i := strings.LastIndexAny(icon, `\/`)
		if i < 0 || !strings.EqualFold(path.Ext(icon), ".exe") {
			return ""
		}
		dir = icon[:i]
	}
	dir = strings.TrimRight(strings.ReplaceAll(dir, "/", `\`), `\`)
	at := slashes(dir)
	parts := strings.Split(at, "/")
	if len(parts) < 2 || len(parts[0]) != 2 || parts[0][1] != ':' || at == strings.TrimSuffix(windir, "/") || strings.HasPrefix(at, strings.TrimSuffix(windir, "/")+"/") {
		return ""
	}
	switch last := parts[len(parts)-1]; {
	case len(parts) == 2 && (strings.HasPrefix(last, "program files") || last == "programdata" || last == "users"),
		parts[1] == "users" && len(parts) == 3,
		strings.HasSuffix(at, "/appdata/local"), strings.HasSuffix(at, "/appdata/roaming"), strings.HasSuffix(at, "/appdata/local/programs"),
		strings.HasSuffix(at, "/common files"), strings.Contains(at, "/package cache"):
		return ""
	}
	return dir
}

// command is how to remove it without questions, or "".
func (u *uninstaller) command() string {
	switch {
	case u.msi && strings.HasPrefix(u.key, "{"):
		return `msiexec.exe /x ` + u.key + ` /qn /norestart`
	case u.quiet != "":
		return u.quiet
	}
	return ""
}

func base(file string) string { return path.Base(slashes(file)) }
