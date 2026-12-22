package win

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func link(ansi, wide string) []byte {
	b := make([]byte, 0x4c)
	b[0] = 0x4c
	b[0x14] = 3
	b = append(b, 4, 0, 1, 2, 3, 4) // the list of ids
	head := 0x1c
	if wide != "" {
		head = 0x24
	}
	i := make([]byte, head)
	binary.LittleEndian.PutUint32(i[4:], uint32(head))
	i[8] = 1
	binary.LittleEndian.PutUint32(i[0x10:], uint32(len(i)))
	i = append(append(i, ansi...), 0)
	if wide != "" {
		binary.LittleEndian.PutUint32(i[0x1c:], uint32(len(i)))
		for _, c := range append(utf16.Encode([]rune(wide)), 0) {
			i = binary.LittleEndian.AppendUint16(i, c)
		}
	}
	binary.LittleEndian.PutUint32(i, uint32(len(i)))
	return append(b, i...)
}

func TestShortcut(t *testing.T) {
	if s := shortcut(link(`C:\Games\a.exe`, "")); s != `C:\Games\a.exe` {
		t.Errorf("ansi: %q", s)
	}
	if s := shortcut(link(`C:\Games\?.exe`, `C:\Games\ü.exe`)); s != `C:\Games\ü.exe` {
		t.Errorf("wide: %q", s)
	}
	full := link(`C:\Games\a.exe`, "")
	for i := range full { // damaged files must not end the service
		shortcut(full[:i])
	}
}

func TestSystem(t *testing.T) {
	for file, want := range map[string]bool{`C:\Windows\System32\notepad.exe`: true, `C:\Windows\Temp\game.exe`: false, `C:\Windowsx\a.exe`: false, `C:\Games\explorer.exe`: false,
		`\\?\C:\WINDOWS\explorer.exe`: true, `C:\Windows\System32\spool\drivers\color\a.exe`: false} {
		if isSystem(slashes(file), slashes(`C:\Windows`)) != want {
			t.Errorf("%s: not %v", file, want)
		}
	}
}

func TestStore(t *testing.T) {
	full := "Microsoft.MinecraftUWP_1.21.0.0_x64__8wekyb3d8bbwe"
	if f := family(full); f != "Microsoft.MinecraftUWP_8wekyb3d8bbwe" {
		t.Error(f)
	}
	if r := resource(full, "ms-resource:AppName"); r != "@{"+full+"?ms-resource://Microsoft.MinecraftUWP/Resources/AppName}" {
		t.Error(r)
	}
	apps, err := storeApps([]byte(`<?xml version="1.0"?><Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10">
<Properties><DisplayName>Blocks</DisplayName></Properties><Applications><Application Id="App"><uap:VisualElements DisplayName="ms-resource:AppName" Square44x44Logo="a\b.png"/></Application>
<Application Id="Bg"><uap:VisualElements AppListEntry="none" Square44x44Logo="x.png"/></Application></Applications></Package>`))
	if err != nil || len(apps) != 2 || apps[0].id != "App" || apps[0].logo != `a\b.png` || apps[0].hidden || !apps[1].hidden || apps[1].name != "Blocks" {
		t.Errorf("%+v, %v", apps, err)
	}
}

func TestOwner(t *testing.T) {
	list := []uninstaller{{key: "Launcher", dir: `C:\Program Files\Launcher`, quiet: `"C:\Program Files\Launcher\u.exe" /S`}, {key: "{1-2}", msi: true, dir: `C:\Program Files\Launcher\games\one\`}, {key: "Icon", icon: `"D:\x\y.exe",0`}, {key: "Root", dir: `C:\`}}
	for file, want := range map[string]string{`C:\Program Files\Launcher\l.exe`: "Launcher", `C:\Program Files\Launcher\games\one\g.exe`: "{1-2}", `D:\x\y.exe`: "Icon", `C:\other\z.exe`: ""} {
		got := ""
		if u := owner(list, slashes(file)); u != nil {
			got = u.key
		}
		if got != want {
			t.Errorf("%s: %q, not %q", file, got, want)
		}
	}
	if c := list[1].command(); c != "msiexec.exe /x {1-2} /qn /norestart" {
		t.Error(c)
	}
	if list[2].command() != "" {
		t.Error("a program with questions is removed anyway")
	}
}

func TestUninstallerFolder(t *testing.T) {
	for _, c := range []struct{ dir, icon, want string }{
		{`C:\Games\Blocks\`, "", `C:\Games\Blocks`},
		{`"C:\Program Files\Paint Shop"`, `C:\other\x.exe,0`, `C:\Program Files\Paint Shop`},
		{"", `"C:\Program Files (x86)\Launcher\launcher.exe",0`, `C:\Program Files (x86)\Launcher`},
		{"C:/Users/Kim/AppData/Local/Programs/Chat/", "", `C:\Users\Kim\AppData\Local\Programs\Chat`},
		{"", `C:\Windows\Installer\{1}\icon.exe`, ""},
		{"", `C:\Some\picture.ico`, ""},
		{`C:\`, "", ""},
		{`C:\Program Files`, "", ""},
		{`C:\Program Files (x86)\Common Files`, "", ""},
		{`C:\Users\Kim`, "", ""},
		{`C:\Users\Kim\AppData\Local`, "", ""},
		{"", "", ""},
	} {
		u := uninstaller{dir: c.dir, icon: c.icon}
		if got := u.folder("c:/windows"); got != c.want {
			t.Errorf("%q %q: got %q, want %q", c.dir, c.icon, got, c.want)
		}
	}
}
