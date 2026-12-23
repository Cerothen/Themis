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
