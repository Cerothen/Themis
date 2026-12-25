package win

import "testing"

func TestWhoCanChangeAFile(t *testing.T) {
	const installer = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
	admin := func(sid string) bool { return sid == "S-1-5-21-1-2-3-1001" }
	for sddl, want := range map[string]bool{
		// Program Files and what an installer puts there.
		"O:" + installer + "G:" + installer + "D:PAI(A;;FA;;;" + installer + ")(A;CIIO;GA;;;" + installer + ")(A;;0x1301bf;;;SY)(A;OICIIO;GA;;;SY)(A;;0x1301bf;;;BA)(A;;0x1200a9;;;BU)(A;OICIIO;GXGR;;;BU)(A;OICIIO;GA;;;CO)(A;;0x1200a9;;;AC)": false,
		"O:BAG:SYD:AI(A;ID;FA;;;SY)(A;ID;FA;;;BA)(A;ID;0x1200a9;;;BU)":                                   false,
		"O:S-1-5-21-1-2-3-1001G:BAD:(A;;FA;;;BA)(A;;FRFX;;;BU)(A;;FA;;;S-1-5-21-1-2-3-1001)":             false, // an administrator's own
		"O:SYG:SYD:(D;;FA;;;BU)(A;;FA;;;SY)":                                                             false,
		"O:SYG:SYD:(A;;FA;;;SY)S:(AU;SAFA;FA;;;WD)":                                                      false,
		"O:BAG:SYD:AI(A;ID;FA;;;SY)(A;ID;FA;;;BA)(A;ID;0x1200a9;;;BU)(A;ID;0x1301bf;;;AU)":               true, // C:\Games
		"O:BAG:SYD:AI(A;OICIID;FA;;;SY)(A;OICIID;FA;;;BA)(A;OICIID;0x1200a9;;;BU)(A;CIID;DCLCRPCR;;;BU)": true, // a folder in ProgramData
		"O:S-1-5-21-1-2-3-1002G:BAD:(A;;FA;;;BA)":                                                        true, // the child's: an owner can give rights
		"O:BAG:BAD:(A;;FA;;;WD)":                                                                         true,
		"O:BAG:BAD:(XA;;FW;;;S-1-5-21-1-2-3-1002;(Exists WIN://X))":                                      true,
		"O:BAG:BAD:(A;;0x40000;;;BU)":                                                                    true,
		"O:BAG:BA":                                                                                       true,
		"O:BAG:BAD:NO_ACCESS_CONTROL":                                                                    true,
		"":                                                                                               true,
	} {
		if got := open(sddl, admin); got != want {
			t.Errorf("%s: %v", sddl, got)
		}
	}
}

func TestStarts(t *testing.T) {
	for line, want := range map[string]string{
		`"C:\Program Files\A b\u.exe" /S`:        `C:\Program Files\A b\u.exe`,
		`C:\Program Files\A b\unins000.EXE /S`:   `C:\Program Files\A b\unins000.EXE`,
		`MsiExec.exe /X{1} /qn`:                  `MsiExec.exe`,
		`C:\Games\remove.cmd C:\Games\other.txt`: `C:\Games\remove.cmd`,
	} {
		if got := starts(line); got != want {
			t.Errorf("%s: %q", line, got)
		}
	}
}

func TestOnDrive(t *testing.T) {
	for p, want := range map[string]bool{`C:\a.exe`: true, `d:/games`: true, `\\evil\share\a.exe`: false, `//evil/share/a.exe`: false, `\\?\UNC\evil\x`: false, `\??\C:\x`: false, `C:`: false, ``: false} {
		if onDrive(p) != want {
			t.Errorf("%q: %v", p, !want)
		}
	}
}

func TestSteering(t *testing.T) {
	for e, want := range map[string]bool{"WEBVIEW2_BROWSER_EXECUTABLE_FOLDER=C:\\x": true, "WebView2_Additional_Browser_Arguments=--remote-debugging-port=9222": true, "PATH=x": false} {
		if steering(e) != want {
			t.Errorf("%q: %v", e, !want)
		}
	}
}
