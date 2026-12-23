//go:build windows

// The Windows app: one program that is the installer, the service, and the helper in each account.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Windows has no time zones in a form Go can read

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/win"
)

func main() {
	what := ""
	if len(os.Args) > 1 {
		what = os.Args[1]
	}
	switch what {
	case "":
		if win.Installed() {
			if err := win.Knock(5 * time.Second); err != nil {
				win.Complain(win.Product + " can't show its pages now: " + err.Error() + ". If this stays, restart the computer.")
			}
			return
		}
		window(nil)
	case "service":
		fail(win.Service())
	case "helper":
		if len(os.Args) < 3 {
			os.Exit(2)
		}
		err := win.Helper(os.Args[2])
		win.Note(err)
		fail(err)
	case "secure":
		if len(os.Args) < 3 {
			os.Exit(2)
		}
		fail(win.Secure(os.Args[2]))
	case "check": // an update is tried this way before it takes over
		fmt.Println(core.Version)
	case "install":
		install(os.Args[2:])
	case "uninstall":
		uninstall()
	case "remove":
		fail(win.Remove())
	default:
		win.Console()
		fmt.Fprintln(os.Stderr, "\n"+strings.ToLower(win.Product)+` for Windows `+core.Version+`

Without arguments it installs itself, or shows its pages when it is installed.

  install [-server https://… -code … [-ca …]] [-quiet]
  uninstall`)
		os.Exit(2)
	}
}

func fail(err error) {
	if err != nil {
		os.Exit(1)
	}
}

func install(args []string) {
	var s core.Settings
	f := flag.NewFlagSet("install", flag.ExitOnError)
	f.StringVar(&s.Server, "server", "", "address of the server")
	f.StringVar(&s.Token, "code", "", "code from Add device")
	f.StringVar(&s.CA, "ca", "", "fingerprint of the server's certificate authority")
	quiet := f.Bool("quiet", false, "no windows; the exit code tells")
	win.Console()
	_ = f.Parse(args)
	var set *core.Settings
	if s.Server != "" || s.Token != "" {
		set = &s
	}
	if !*quiet {
		window(set)
		return
	}
	if !win.Elevated() {
		fmt.Fprintln(os.Stderr, "This needs an administrator's command window.")
		os.Exit(1)
	}
	if err := put(set); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// put installs, with the settings the server put into this program unless others were given.
func put(s *core.Settings) error {
	if s == nil {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		if s, err = core.BuiltIn(self); err != nil {
			return err
		}
	}
	return win.Install(s)
}

// window installs for somebody who clicked on the file.
func window(s *core.Settings) {
	if !win.Elevated() {
		line := []string{"install"}
		if s != nil {
			for name, v := range map[string]string{"-server": s.Server, "-code": s.Token, "-ca": s.CA} {
				if v != "" {
					line = append(line, name, syscall.EscapeArg(v))
				}
			}
		}
		if err := win.Elevate(strings.Join(line, " ")); err != nil {
			win.Complain("Couldn't install " + win.Product + ": " + err.Error() + ".")
			os.Exit(1)
		}
		return
	}
	if err := put(s); err != nil {
		win.Complain("Couldn't install " + win.Product + ": " + err.Error() + ".")
		os.Exit(1)
	}
	if err := win.WebView(); err != nil {
		win.Complain(win.Product + " is installed, but its pages need Microsoft's WebView2 runtime, which couldn't be installed: " + err.Error() + ".\n\nGet it from https://developer.microsoft.com/microsoft-edge/webview2 and restart the computer.")
		os.Exit(1)
	}
	// The helper of this account starts with the service and needs a moment.
	time.Sleep(3 * time.Second)
	if err := win.Knock(30 * time.Second); err != nil {
		win.Complain(win.Product + " is installed, but can't show its pages yet: " + err.Error() + ".\n\nRestart the computer.")
		os.Exit(1)
	}
}

func uninstall() {
	if !win.Elevated() {
		if err := win.Elevate("uninstall"); err != nil {
			win.Complain("Couldn't remove " + win.Product + ": " + err.Error() + ".")
			os.Exit(1)
		}
		return
	}
	if !win.Ask("Remove " + win.Product + " and all its rules from this computer?") {
		return
	}
	if err := win.Uninstall(); err != nil {
		win.Complain("Couldn't remove " + win.Product + ": " + err.Error() + ".")
		os.Exit(1)
	}
}
