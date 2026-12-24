package v1

import "testing"

func TestOlder(t *testing.T) {
	for _, x := range []struct {
		have, want string
		older      bool
	}{{"3.0.20", "3.0.21", true}, {"3.0.20.0", "3.0.20", false}, {"146.0.1", "146.0", false}, {"9.2", "10.1", true}, {"", "1", false}, {"1", "", false}, {"beta", "2", false}, {"v1.2-rc1", "1.3", true}} {
		if older(x.have, x.want) != x.older {
			t.Errorf("%q against %q", x.have, x.want)
		}
	}
}

func TestIsInstalled(t *testing.T) {
	have := map[string]string{"vlc.exe": "3", `c:\program files\paint\*`: "5", `c:\games\chess\*`: "", "org.app": "1"}
	for entry, want := range map[string]bool{"org.app": true, "org.ap": false, "VLC.exe": true, `C:\Program Files\VideoLAN\vlc.exe`: true, `C:\Program Files\Paint\*`: true, "c:/program files/paint/*": true, `C:\Games\*`: true, `C:\Game\*`: false} {
		if _, ok := isInstalled(have, entry); ok != want {
			t.Errorf("%s: %v", entry, ok)
		}
	}
}
