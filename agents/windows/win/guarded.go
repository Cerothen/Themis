package win

import (
	"regexp"
	"strconv"
	"strings"
)

// The service has every right on the computer, so it must never run a program, or believe what one
// says about itself, where a child could have put it. What decides is Windows' own list of rights,
// in its text form (SDDL).

// strong are the owners that may change such a file: Windows, the group of administrators, the
// built-in administrator and the installer of Windows. Creator and owner rights stand for the owner,
// who is checked too.
var strong = map[string]bool{"SY": true, "BA": true, "LA": true, "CO": true, "OW": true, "S-1-5-18": true, "S-1-5-32-544": true}

const servicesSID = "S-1-5-80-" // of single services, such as the installer of Windows

// changing are the rights to write a file or put one into a folder, to delete, and to give rights.
const changing = 0x2 | 0x4 | 0x40 | 0x10000 | 0x40000 | 0x80000 | 0x10000000 | 0x40000000

var rightNames = map[string]uint64{"GA": 0x10000000, "GX": 0x20000000, "GW": 0x40000000, "GR": 0x80000000, "RC": 0x20000, "SD": 0x10000, "WD": 0x40000, "WO": 0x80000,
	"FA": 0x1f01ff, "FR": 0x120089, "FW": 0x120116, "FX": 0x1200a0, "CC": 0x1, "DC": 0x2, "LC": 0x4, "SW": 0x8, "RP": 0x10, "WP": 0x20, "DT": 0x40, "LO": 0x80, "CR": 0x100}

var (
	ownerRe = regexp.MustCompile(`^O:(S-[0-9-]+|[A-Z]{2})`)
	entryRe = regexp.MustCompile(`\(([^()]*(?:\([^()]*\)[^()]*)*)\)`)
)

func rightsOf(s string) uint64 {
	if n, err := strconv.ParseUint(s, 0, 32); err == nil {
		return n
	}
	var all uint64
	for ; len(s) >= 2; s = s[2:] {
		n, ok := rightNames[s[:2]]
		if !ok {
			return changing // unknown: the worst
		}
		all |= n
	}
	return all
}

// open reports whether somebody other than Windows and administrators can change what these rights
// protect. admin tells whether an account is an administrator.
func open(sddl string, admin func(sid string) bool) bool {
	fine := func(sid string) bool { return strong[sid] || strings.HasPrefix(sid, servicesSID) || admin(sid) }
	o := ownerRe.FindStringSubmatch(sddl)
	if o == nil || !fine(o[1]) {
		return true
	}
	_, list, ok := strings.Cut(sddl, "D:")
	if !ok || strings.HasPrefix(list, "NO_ACCESS_CONTROL") {
		return true // no list at all lets everybody do everything
	}
	list, _, _ = strings.Cut(list, "S:(") // what is audited
	for _, m := range entryRe.FindAllStringSubmatch(list, -1) {
		f := strings.Split(m[1], ";")
		if len(f) < 6 {
			return true
		}
		inheritOnly := false
		for flags := f[1]; len(flags) >= 2; flags = flags[2:] {
			inheritOnly = inheritOnly || flags[:2] == "IO"
		}
		if !strings.HasSuffix(f[0], "A") || inheritOnly { // it refuses something, or is only for what is inside
			continue
		}
		if rightsOf(f[2])&changing != 0 && !fine(f[5]) {
			return true
		}
	}
	return false
}

// starts is the program that a command line starts: what is in quotes, or everything up to the
// first ".exe".
func starts(line string) string {
	line = strings.TrimSpace(line)
	if rest, ok := strings.CutPrefix(line, `"`); ok {
		file, _, _ := strings.Cut(rest, `"`)
		return file
	}
	if i := strings.Index(strings.ToLower(line), ".exe"); i >= 0 {
		return line[:i+4]
	}
	file, _, _ := strings.Cut(line, " ")
	return file
}

// onDrive reports whether a path is on one of the computer's own drives. A path a child wrote
// somewhere may name a computer on the network, which the service must not sign in to.
func onDrive(p string) bool {
	return len(p) > 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') && (p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z'
}

// steering are the settings of an account that change which browser shows our pages, or let another
// program look into it.
func steering(env string) bool {
	name, _, _ := strings.Cut(strings.ToUpper(env), "=")
	return strings.HasPrefix(name, "WEBVIEW2_") || strings.HasPrefix(name, "COREWEBVIEW2_")
}
