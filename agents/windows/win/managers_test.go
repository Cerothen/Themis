package win

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Cerothen/themis/agents/windows/core"
)

func TestOwn(t *testing.T) {
	for id, want := range map[string]bool{serviceName: true, `ARP\Machine\X64\` + serviceName: true, "Git.Git": false, "": false} {
		if own(id) != want {
			t.Errorf("%q: %v", id, !want)
		}
	}
}

func TestWingetTable(t *testing.T) {
	out := "\r   - \r   \\ \r" + strings.Join([]string{
		"Name                    ID                   Version    Verfügbar  Quelle",
		"--------------------------------------------------------------------------",
		"Mozilla Firefox (x64)   Mozilla.Firefox      145.0      146.0.1    winget",
		"微信                    Tencent.WeChat       3.9.12                winget",
		"Old Tool                ARP\\Machine\\X86\\Old 1.0",
		"A long one              Some.Very.Long.Iden… 1          2          winget",
		"Git                     Git.Git              < 2.47                winget",
		"",
		"1 package has a pin",
	}, "\r\n")
	want := []core.Package{
		{Manager: "winget", ID: "Mozilla.Firefox", Name: "Mozilla Firefox (x64)", Version: "145.0", Available: "146.0.1"},
		{Manager: "winget", ID: "Tencent.WeChat", Name: "微信", Version: "3.9.12"},
		{Manager: "winget", ID: "Git.Git", Name: "Git", Version: "2.47"},
	}
	if got := wingetRows(out, true); !reflect.DeepEqual(got, want) {
		t.Errorf("list: %+v", got)
	}
	if got := wingetRows("No installed package found matching input criteria.", true); got != nil {
		t.Errorf("nothing found: %+v", got)
	}
	search := "Name     Id           Version Match        Source\n----------------------------------------------\n7-Zip    7zip.7zip    24.09   Moniker: 7z  winget\n"
	if got := wingetRows(search, false); len(got) != 1 || got[0].ID != "7zip.7zip" || got[0].Available != "" {
		t.Errorf("search: %+v", got)
	}
}

func TestOtherManagers(t *testing.T) {
	l := newer(chocoRows("Chocolatey v2.5\r\ngit|2.40.0\r\nvlc|3.0.20\r\n"), chocoRows("git|2.40.0|2.47.1|false\r\n"))
	if len(l) != 2 || l[0].Available != "2.47.1" || l[1].Available != "" || l[1].ID != "vlc" {
		t.Errorf("chocolatey: %+v", l)
	}
	u, err := unigetRows("starting\n"+`{"status":"success","packages":[{"name":"TypeScript","id":"typescript","version":"5.9","newVersion":"6.0","manager":"npm"},{"name":"Git","id":"Git.Git","version":"2","manager":"Winget"}]}`, map[string]bool{"winget": true})
	if err != nil || len(u) != 1 || u[0].ID != "npm/typescript" || u[0].Available != "6.0" {
		t.Errorf("unigetui: %+v %v", u, err)
	}
	if _, err := unigetRows(`{"status":"error","message":"no session"}`, nil); err == nil {
		t.Error("an error was taken for an empty list")
	}
	if a, b := `C:\X\Microsoft.DesktopAppInstaller_1.9.2.0_x64__8w`, `C:\X\Microsoft.DesktopAppInstaller_1.27.3.0_x64__8w`; compareVersions(packageVersion(a), packageVersion(b)) >= 0 {
		t.Error("1.27 is newer than 1.9")
	}
	if s := lastLine("Downloading\r\n██▒▒ 40%\r\nThe installer failed with 1603\r\n  - \r\n"); s != "The installer failed with 1603" {
		t.Errorf("reason: %q", s)
	}
}

func TestUnigetStatus(t *testing.T) {
	for out, want := range map[string]bool{`{"running":true,"transport":"named-pipe"}`: true, `{"running":false}`: false, "": false, "uniget: Could not start": false} {
		if unigetRuns(out) != want {
			t.Errorf("%q: not %v", out, want)
		}
	}
	l, err := unigetRows(`{"status":"success","packages":[{"id":"VLC","manager":"installer"},{"id":"9N","manager":"microsoft-store"},{"id":"7zip","manager":"scoop"}]}`, map[string]bool{})
	if err != nil || len(l) != 1 || l[0].ID != "scoop/7zip" {
		t.Errorf("Windows' own lists: %+v %v", l, err)
	}
}

func TestSources(t *testing.T) {
	keys := chocoKeys([]byte("\ufeff" + `<?xml version="1.0" encoding="utf-8"?><registrySnapshot xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><user>S-1-5-18</user><keys><key installerType="InnoSetup" displayName="Git"><RegistryView>Registry64</RegistryView><KeyPath>HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Git_is1</KeyPath><UninstallString><![CDATA["C:\Git\unins000.exe"]]></UninstallString></key></keys></registrySnapshot>`))
	if !reflect.DeepEqual(keys, []string{"Git_is1"}) {
		t.Fatalf("notes: %q", keys)
	}
	found := []core.Package{
		{Manager: "winget", ID: "Git.Git", Name: "Git", Version: "2.47"},
		{Manager: "winget", ID: "Mozilla.Firefox", Name: "Mozilla Firefox (x64 en-US)", Version: "146"},
		{Manager: "winget", ID: "Long.Name", Name: "A very long na…", Version: "1"},
		{Manager: "winget", ID: "Tool.8", Name: "Tool", Version: "8"},
		{Manager: "winget", ID: "9NBLGGH4", Name: "Paint 3D", Version: "6"},
		{Manager: "chocolatey", ID: "git.install", Name: "git.install", Version: "2.47"},
		{Manager: "unigetui", ID: "npm/git", Name: "Git"},
	}
	entries := []entry{
		{key: "Git_is1", name: "Git", version: "2.47", apps: []string{"git-bash.exe", "git-cmd.exe"}},
		{key: "Mozilla Firefox", name: "Mozilla Firefox (x64 en-US)", version: "146.0", apps: []string{"firefox.exe"}},
		{key: "{1}", name: "A very long name indeed", version: "1"},
		{key: "{8}", name: "Tool", version: "8", apps: []string{"tool8.exe"}},
		{key: "{9}", name: "Tool", version: "9", apps: []string{"tool9.exe"}},
		{key: "paint_x", name: "Paint 3D", version: "6", store: true, apps: []string{"paint_x"}},
		{key: "clock_x", name: "Clock", version: "1", store: true, apps: []string{"clock_x"}},
	}
	got := map[string][]string{}
	for _, p := range sources(found, entries, map[string][]string{"git.install": keys}) {
		got[p.Manager+" "+p.ID] = p.Apps
	}
	want := map[string][]string{
		"chocolatey git.install": {"git-bash.exe", "git-cmd.exe"}, // and not once more from winget
		"unigetui npm/git":       nil,
		"winget Mozilla.Firefox": {"firefox.exe"},
		"winget Long.Name":       nil,
		"winget Tool.8":          {"tool8.exe"},
		"winget 9NBLGGH4":        {"paint_x"},
		`manual ARP\{9}`:         {"tool9.exe"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}
