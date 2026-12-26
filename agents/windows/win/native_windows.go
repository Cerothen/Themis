package win

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// What golang.org/x/sys/windows doesn't have.
var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	shlwapi  = windows.NewLazySystemDLL("shlwapi.dll")
	netapi32 = windows.NewLazySystemDLL("netapi32.dll")
	wtsapi32 = windows.NewLazySystemDLL("wtsapi32.dll")
	userenv  = windows.NewLazySystemDLL("userenv.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")
	winmm    = windows.NewLazySystemDLL("winmm.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")
	icu      = windows.NewLazySystemDLL("icu.dll")
	appmodel = kernel32
)

type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) w() int32 { return r.Right - r.Left }
func (r rect) h() int32 { return r.Bottom - r.Top }

type point struct{ X, Y int32 }

func ptr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("?")
	}
	return p
}

// call runs a function that may be missing on older versions of Windows.
//
// The pragma keeps what the arguments point to alive and in its place during the call. Without it
// Windows writes into a stack that has moved: its answer is lost and somebody else's memory is
// damaged. It only sees uintptr(unsafe.Pointer(…)) written in the call itself, so a function that
// returns such a number, or a closure around this one, must not be used for pointers.
//
//go:uintptrescapes
func call(p *windows.LazyProc, args ...uintptr) uintptr {
	if p.Find() != nil {
		return 0
	}
	r, _, _ := p.Call(args...)
	return r
}

//go:uintptrescapes
func u32(name string, args ...uintptr) uintptr { return call(user32.NewProc(name), args...) }

// processPath is the program a process runs.
func processPath(h windows.Handle) (string, error) {
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}

// processFamily is the package family of a Store app's process, or "".
func processFamily(h windows.Handle) string {
	buf := make([]uint16, 256)
	n := uint32(len(buf))
	p := appmodel.NewProc("GetPackageFamilyName")
	if p.Find() != nil {
		return ""
	}
	if r, _, _ := p.Call(uintptr(h), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// processUser is the account a process runs in.
func processUser(h windows.Handle) (string, error) {
	var t windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &t); err != nil {
		return "", err
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// versionStrings reads fields of a program's version details.
func versionStrings(file string, names ...string) map[string]string {
	out := map[string]string{}
	n, err := windows.GetFileVersionInfoSize(file, nil)
	if err != nil || n == 0 {
		return out
	}
	b := make([]byte, n)
	if windows.GetFileVersionInfo(file, 0, n, unsafe.Pointer(&b[0])) != nil {
		return out
	}
	var p unsafe.Pointer
	var size uint32
	langs := []string{"040904b0", "040904e4", "000004b0"}
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&p), &size) == nil && size >= 4 {
		t := *(*[2]uint16)(p)
		langs = append([]string{fmt.Sprintf("%04x%04x", t[0], t[1])}, langs...)
	}
	for _, name := range names {
		for _, l := range langs {
			if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\StringFileInfo\`+l+`\`+name, unsafe.Pointer(&p), &size) == nil && size > 0 {
				if s := windows.UTF16ToString(unsafe.Slice((*uint16)(p), size)); s != "" {
					out[name] = s
					break
				}
			}
		}
	}
	return out
}

// signature is the certificate a program is signed with and the name on it, or nothing (many of
// Windows' files are signed elsewhere). It doesn't prove the file whole; trusted does.
func signature(file string) (der []byte, name string) {
	var store, msg windows.Handle
	if windows.CryptQueryObject(windows.CERT_QUERY_OBJECT_FILE, unsafe.Pointer(ptr(file)), windows.CERT_QUERY_CONTENT_FLAG_PKCS7_SIGNED_EMBED, windows.CERT_QUERY_FORMAT_FLAG_BINARY, 0,
		nil, nil, nil, &store, &msg, nil) != nil {
		return nil, ""
	}
	defer windows.CertCloseStore(store, 0)
	crypt32 := windows.NewLazySystemDLL("crypt32.dll")
	defer call(crypt32.NewProc("CryptMsgClose"), uintptr(msg))
	// CMSG_SIGNER_CERT_INFO_PARAM names the certificate among those in the file.
	const certInfoParam, findSubject = 7, 11 << 16
	var n uint32
	get := crypt32.NewProc("CryptMsgGetParam")
	if call(get, uintptr(msg), certInfoParam, 0, 0, uintptr(unsafe.Pointer(&n))) == 0 || n == 0 {
		return nil, ""
	}
	info := make([]uint64, n/8+1)
	if call(get, uintptr(msg), certInfoParam, 0, uintptr(unsafe.Pointer(&info[0])), uintptr(unsafe.Pointer(&n))) == 0 {
		return nil, ""
	}
	cert, err := windows.CertFindCertificateInStore(store, windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING, 0, findSubject, unsafe.Pointer(&info[0]), nil)
	if err != nil {
		return nil, ""
	}
	defer windows.CertFreeCertificateContext(cert)
	der = append(der, unsafe.Slice(cert.EncodedCert, cert.Length)...)
	buf := make([]uint16, 256)
	if windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, &buf[0], uint32(len(buf))) <= 1 {
		return der, ""
	}
	return der, windows.UTF16ToString(buf)
}

// trusted reports whether Windows accepts a program's signature.
func trusted(file string) bool {
	fi := &windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: ptr(file)}
	d := &windows.WinTrustData{Size: uint32(unsafe.Sizeof(windows.WinTrustData{})), UIChoice: windows.WTD_UI_NONE, RevocationChecks: windows.WTD_REVOKE_NONE, UnionChoice: windows.WTD_CHOICE_FILE,
		StateAction: windows.WTD_STATEACTION_VERIFY, ProvFlags: windows.WTD_CACHE_ONLY_URL_RETRIEVAL, FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(fi)}
	err := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, d)
	d.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, d)
	return err == nil
}

// ianaZone is the computer's time zone the way everybody else names it, or "" before Windows 10 1903.
func ianaZone() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, err := k.GetStringValue("TimeZoneKeyName")
	if err != nil {
		return ""
	}
	f := icu.NewProc("ucal_getTimeZoneIDForWindowsID")
	if f.Find() != nil {
		return ""
	}
	out, status := make([]uint16, 128), int32(0)
	n, _, _ := f.Call(uintptr(unsafe.Pointer(ptr(name))), ^uintptr(0), 0, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), uintptr(unsafe.Pointer(&status)))
	if status > 0 || int32(n) <= 0 || int(int32(n)) > len(out) {
		return ""
	}
	return windows.UTF16ToString(out[:n])
}

// displayWanted reports whether a program, such as a video, keeps the screen on.
func displayWanted() bool {
	var flags uint32
	const systemExecutionState, displayRequired = 16, 2
	r := call(powrprof.NewProc("CallNtPowerInformation"), systemExecutionState, 0, 0, uintptr(unsafe.Pointer(&flags)), 4)
	return r == 0 && flags&displayRequired != 0
}
