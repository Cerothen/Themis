package win

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/core"
)

const (
	administrators = "S-1-5-32-544"
	ordinary       = "S-1-5-32-545" // the group Users
)

// Users are the accounts of the computer, whether they are signed in or not.
func (h *host) Users() []api.User {
	admins := members(administrators)
	seen := map[string]bool{}
	var out []api.User
	add := func(sid, name string) {
		if seen[sid] || name == "" {
			return
		}
		seen[sid] = true
		kind := "user"
		switch {
		case admins[sid]:
			kind = "admin"
		case strings.HasSuffix(sid, "-501"):
			kind = "guest"
		}
		out = append(out, api.User{Key: sid, Name: name, Kind: kind, Managed: true})
	}
	var b *byte
	var n, total uint32
	const normalAccounts = 2
	if windows.NetUserEnum(nil, 1, normalAccounts, &b, ^uint32(0), &n, &total, nil) == nil && b != nil {
		type info struct {
			name, password *uint16
			age, priv      uint32
			home, comment  *uint16
			flags          uint32
			script         *uint16
		}
		const disabled = 2
		for _, u := range unsafe.Slice((*info)(unsafe.Pointer(b)), n) {
			name := windows.UTF16PtrToString(u.name)
			if sid, _, _, err := windows.LookupSID("", name); err == nil && u.flags&disabled == 0 {
				add(sid.String(), name)
			}
		}
		_ = windows.NetApiBufferFree(b)
	}
	// Accounts of a work or school that have used this computer.
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`, registry.ENUMERATE_SUB_KEYS); err == nil {
		list, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, s := range list {
			if !strings.HasPrefix(s, "S-1-12-1-") && !strings.HasPrefix(s, "S-1-5-21-") {
				continue
			}
			if sid, err := windows.StringToSid(s); err == nil {
				if name, domain, _, err := sid.LookupAccount(""); err == nil && !strings.EqualFold(domain, computer()) {
					add(s, name)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b api.User) int { return strings.Compare(a.Key, b.Key) })
	return out
}

func computer() string { s, _ := windows.ComputerName(); return s }

// members of a group, by SID.
func members(group string) map[string]bool {
	out := map[string]bool{}
	sid, err := windows.StringToSid(group)
	if err != nil {
		return out
	}
	name, _, _, err := sid.LookupAccount("") // its name depends on the language of Windows
	if err != nil {
		return out
	}
	var b *byte
	var n, total uint32
	if call(netapi32.NewProc("NetLocalGroupGetMembers"), 0, uintptr(unsafe.Pointer(ptr(name))), 0, uintptr(unsafe.Pointer(&b)), ^uintptr(0)&0xffffffff, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&total)), 0) != 0 || b == nil {
		return out
	}
	defer func() { _ = windows.NetApiBufferFree(b) }()
	for _, s := range unsafe.Slice((**windows.SID)(unsafe.Pointer(b)), n) {
		out[s.String()] = true
	}
	return out
}

// CreateUser adds a standard account without a password.
func (h *host) CreateUser(name string) (string, error) {
	if name == "" || len([]rune(name)) > 20 || strings.ContainsAny(name, `"/\[]:;|=,+*?<>@`) || strings.Trim(name, ". ") == "" {
		return "", errors.New(`Windows wants a name of 1 to 20 characters without " / \ [ ] : ; | = , + * ? < > @`)
	}
	_, err := powershell(2*time.Minute, `$ErrorActionPreference='Stop'; $u = New-LocalUser -Name $env:THEMIS_ARG -NoPassword; Set-LocalUser -SID $u.SID -PasswordNeverExpires $true; Add-LocalGroupMember -SID '`+ordinary+`' -Member $u`, name)
	if err != nil {
		return "", err
	}
	return "Added " + name + ". Windows prepares the account when it is used the first time.", nil
}

func (h *host) RemoveUser(key string) (string, error) {
	i := slices.IndexFunc(h.Users(), func(u api.User) bool { return u.Key == key })
	switch {
	case i < 0 || !strings.HasPrefix(key, "S-1-5-21-"):
		return "", errors.New("there is no such account on this computer")
	case members(administrators)[key]:
		return "", errors.New("this account is an administrator; remove it on the computer")
	}
	if _, err := powershell(5*time.Minute, `$ErrorActionPreference='Stop'; quser 2>$null | Out-Null
$p = Get-CimInstance Win32_UserProfile -Filter "SID='$env:THEMIS_ARG'"
if ($p -and $p.Loaded) { throw 'Somebody is signed in to this account. Sign it out first.' }
Remove-LocalUser -SID $env:THEMIS_ARG
if ($p) { $p | Remove-CimInstance }`, key); err != nil {
		return "", err
	}
	return "Removed the account and its files.", nil
}

// SetPassword changes the password of the account in use. Accounts that belong to Microsoft have
// theirs on the internet.
func (h *host) SetPassword(s core.Seat, password string) error {
	if s.Account == "" {
		return errors.New("nobody is signed in to Windows")
	}
	_, err := powershell(time.Minute, `$ErrorActionPreference='Stop'; $sid, $new = $env:THEMIS_ARG -split ' ', 2
$u = Get-LocalUser -SID $sid
if ($u.PrincipalSource -eq 'MicrosoftAccount') { throw 'This is a Microsoft account; its password can only be changed at Microsoft.' }
if ($new) { $s = ConvertTo-SecureString $new -AsPlainText -Force } else { $s = New-Object System.Security.SecureString }
Set-LocalUser -SID $sid -Password $s`, s.Account+" "+password)
	return err
}
