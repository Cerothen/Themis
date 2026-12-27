package win

import (
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/UserExistsError/conpty"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/core"
)

func machine(key, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return strings.TrimSpace(s)
}

func (h *host) Facts() core.Facts {
	const version, bios = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, `HARDWARE\DESCRIPTION\System\BIOS`
	f := core.Facts{Model: machine(bios, "SystemProductName"), Manufacturer: machine(bios, "SystemManufacturer"), Tier: "device_owner", Zone: ianaZone(), Battery: battery(), SignedBy: ownSigner(h.self)}
	f.Name, _ = os.Hostname()
	f.Build, _ = strconv.Atoi(machine(version, "CurrentBuildNumber"))
	f.OSVersion = machine(version, "ProductName")
	if f.Build >= 22000 { // Windows 11 still calls itself 10 here
		f.OSVersion = strings.Replace(f.OSVersion, "Windows 10", "Windows 11", 1)
	}
	if v := machine(version, "DisplayVersion"); v != "" {
		f.OSVersion += " " + v
	}
	f.WebEngine = webView()
	cannot := func(ok bool, feature, reason string) {
		c := api.Capability{Feature: feature, Available: ok}
		if !ok {
			c.Reason = reason
		}
		f.Capabilities = append(f.Capabilities, c)
	}
	cannot(f.WebEngine > 0, "apps.custom_games", "The WebView2 runtime isn't installed")
	cannot(exists(wireguardExe()), "connectivity.wireguard", "WireGuard for Windows isn't installed")
	cannot(conpty.IsConPtyAvailable(), "device.terminal", "Needs Windows 10 version 1809 or later")
	cannot(true, "screen.live_sound", "")
	cannot(true, "screen.live_pause", "")
	cannot(true, "device.volume_limit", "")
	triggerFacts(cannot)
	cannot(wlanAPI.Load() == nil, "connectivity.keep_wifi_on", "This computer has no Wi-Fi")
	cannot(roAPI.Load() == nil, "connectivity.bluetooth_power", "Needs Windows 10 or later")
	err := error(nil)
	if h.filterErr != nil {
		err = h.filterErr()
	}
	cannot(err == nil, "connectivity.dns_filter", "Another program uses port 53")
	return f
}

// webView is the version of the runtime that shows the pages, or 0.
func webView() int {
	const client = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, at := range []string{`SOFTWARE\WOW6432Node\`, `SOFTWARE\`} {
		n, _, _ := strings.Cut(machine(at+client, "pv"), ".")
		if v, err := strconv.Atoi(n); err == nil && v > 0 {
			return v
		}
	}
	return 0
}

func battery() *int {
	var s struct {
		ac, flag, percent, saver byte
		life, full               uint32
	}
	if call(kernel32.NewProc("GetSystemPowerStatus"), uintptr(unsafe.Pointer(&s))) == 0 || s.flag&128 != 0 || s.percent > 100 {
		return nil
	}
	n := int(s.percent)
	return &n
}

var ownOnce sync.Map

// ownSigner is the fingerprint of the certificate this program is signed with.
func ownSigner(file string) string {
	if s, ok := ownOnce.Load(file); ok {
		return s.(string)
	}
	s := ""
	if der, _ := signature(file); der != nil {
		s = api.SHA256(der)
	}
	ownOnce.Store(file, s)
	return s
}

// Wipe starts Windows' own reset, which deletes every account and file. Windows restarts a
// little later.
func (h *host) Wipe() error {
	_, err := powershell(5*time.Minute, `$ErrorActionPreference='Stop'
$n = 'root\cimv2\mdm\dmmap'; $s = New-CimSession
$i = Get-CimInstance -Namespace $n -ClassName MDM_RemoteWipe -Filter "ParentID='./Vendor/MSFT' and InstanceID='RemoteWipe'"
if (-not $i) { throw 'This Windows has no reset that a program can start.' }
$p = New-Object Microsoft.Management.Infrastructure.CimMethodParametersCollection
$p.Add([Microsoft.Management.Infrastructure.CimMethodParameter]::Create('param', '', 'String', 'In'))
$s.InvokeMethod($n, $i, 'doWipeMethod', $p) | Out-Null`, "")
	return err
}

// trustCert makes Windows accept programs signed with a certificate.
func trustCert(der []byte) error {
	for _, name := range []string{"ROOT", "TrustedPublisher"} {
		if err := inStore(name, func(store windows.Handle) error {
			c, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &der[0], uint32(len(der)))
			if err != nil {
				return err
			}
			defer windows.CertFreeCertificateContext(c)
			return windows.CertAddCertificateContextToStore(store, c, windows.CERT_STORE_ADD_REPLACE_EXISTING, nil)
		}); err != nil {
			return err
		}
	}
	return nil
}

// distrustCert takes it away again.
func distrustCert(der []byte) {
	for _, name := range []string{"ROOT", "TrustedPublisher"} {
		_ = inStore(name, func(store windows.Handle) error {
			want, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &der[0], uint32(len(der)))
			if err != nil {
				return err
			}
			defer windows.CertFreeCertificateContext(want)
			const existing = 13 << 16
			have, err := windows.CertFindCertificateInStore(store, windows.X509_ASN_ENCODING, 0, existing, unsafe.Pointer(want), nil)
			if err != nil {
				return err
			}
			return windows.CertDeleteCertificateFromStore(have) // frees it too
		})
	}
}

func inStore(name string, f func(windows.Handle) error) error {
	p := ptr(name)
	s, err := windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM, 0, 0, windows.CERT_SYSTEM_STORE_LOCAL_MACHINE, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(s, 0)
	return f(s)
}

// Update puts a new version in the place of this one. The core has compared its hash with what the
// server signed; this makes sure that it is also signed with the key the server announced.
func (h *host) Update(file string, r *api.Release) error {
	der, _ := signature(file)
	if r.SignedBy != "" {
		if der == nil || api.SHA256(der) != r.SignedBy {
			return errors.New("it isn't signed by this server")
		}
		if err := trustCert(der); err != nil {
			h.log.Warn("could not add the certificate to Windows", "err", err)
		}
	}
	if b, _ := os.ReadFile(h.refused()); string(b) == r.Version {
		return errors.New("this version didn't stay up on this computer before; upload a newer one")
	}
	if out, err := run(30*time.Second, nil, file, "check"); err != nil {
		return errors.New("the new version doesn't start: " + err.Error() + out)
	}
	old, next := h.self+".old", h.self+".new"
	if err := copyFile(file, next); err != nil {
		return err
	}
	_ = os.Remove(old)
	_ = os.Remove(h.trial())
	if err := os.Rename(h.self, old); err != nil {
		return err
	}
	if err := os.Rename(next, h.self); err != nil {
		return errors.Join(err, os.Rename(old, h.self))
	}
	_ = os.Remove(file)
	_ = os.WriteFile(h.refused()+".maybe", []byte(r.Version), 0o600)
	h.log.Info("starting the new version", "version", r.Version)
	h.exit(1) // Windows starts a service again that ended with an error
	return nil
}

func (h *host) trial() string   { return h.dir + `\starts` }  // one dot for each start
func (h *host) refused() string { return h.dir + `\refused` } // the version that failed

// settleUpdate goes back to the version before when a new one keeps failing to run for two minutes.
func (h *host) settleUpdate() (back bool) {
	old := h.self + ".old"
	if !exists(old) {
		return false
	}
	b, _ := os.ReadFile(h.trial())
	if len(b) >= 5 {
		h.log.Error("the new version doesn't stay up; going back to the one before")
		bad := h.self + ".bad"
		_ = os.Remove(bad)
		if os.Rename(h.self, bad) == nil && os.Rename(old, h.self) == nil {
			_ = os.Remove(h.trial())
			_ = os.Rename(h.refused()+".maybe", h.refused())
			return true
		}
	}
	_ = os.WriteFile(h.trial(), append(b, '.'), 0o600)
	time.AfterFunc(2*time.Minute, func() {
		_ = os.Remove(old)
		_ = os.Remove(h.trial())
		_ = os.Remove(h.self + ".bad")
	})
	return false
}
