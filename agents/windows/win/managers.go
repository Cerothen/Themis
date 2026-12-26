package win

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/Cerothen/themis/agents/windows/core"
)

// Reading what package managers print. Running them is in managers_windows.go.

// own reports whether an id of an installed program, also as a package manager writes it
// (ARP\Machine\X64\name), is this agent.
func own(id string) bool {
	return strings.EqualFold(id[strings.LastIndexByte(id, '\\')+1:], serviceName)
}

// cells is how many columns of a console a character takes.
func cells(r rune) int {
	if r >= 0x1100 && (r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff || r >= 0xfe30 && r <= 0xfe6f || r >= 0xff00 && r <= 0xff60 || r >= 0xffe0 && r <= 0xffe6 || r >= 0x1f300 && r <= 0x1faff) {
		return 2
	}
	return 1
}

// table reads the rows under a line of dashes. Columns start where the words above that line start,
// whatever the language of Windows is.
func table(out string) (rows [][]string) {
	var last string
	var starts []int
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if i := strings.LastIndexByte(line, '\r'); i >= 0 {
			line = line[i+1:] // what a progress bar left before it
		}
		line = strings.TrimRight(line, " \r")
		if starts == nil {
			if len(line) > 10 && strings.Trim(line, "-") == "" {
				at, space := 0, true
				for _, r := range last {
					if r != ' ' && space {
						starts = append(starts, at)
					}
					space = r == ' '
					at += cells(r)
				}
			}
			last = line
			continue
		}
		if line == "" {
			break // more tables follow, about packages that need something special
		}
		row := make([]string, len(starts))
		at, col := 0, 0
		var b strings.Builder
		for _, r := range line {
			for col+1 < len(starts) && at >= starts[col+1] {
				row[col] = strings.TrimSpace(b.String())
				b.Reset()
				col++
			}
			b.WriteRune(r)
			at += cells(r)
		}
		row[col] = strings.TrimSpace(b.String())
		rows = append(rows, row)
	}
	return rows
}

// wingetRows reads "winget list" and "winget search". Rows without a source are programs that
// winget only found in Windows' own list; those are in the list of apps already. Names that were
// cut off can't be used.
func wingetRows(out string, installed bool) (l []core.Package) {
	for _, r := range table(out) {
		if len(r) < 4 || r[1] == "" || strings.HasSuffix(r[1], "…") || strings.ContainsAny(r[1], " ") || r[len(r)-1] == "" {
			continue
		}
		p := core.Package{Manager: "winget", ID: r[1], Name: r[0], Version: strings.TrimPrefix(r[2], "< ")}
		if installed && len(r) > 4 {
			p.Available = r[3]
		}
		l = append(l, p)
	}
	return l
}

// chocoRows reads "name|version" lines, and with updates "name|now|newer|pinned".
func chocoRows(out string) (l []core.Package) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) < 2 || f[0] == "" || strings.ContainsRune(f[0], ' ') {
			continue
		}
		p := core.Package{Manager: "chocolatey", ID: f[0], Name: f[0], Version: f[1]}
		if len(f) > 3 && f[2] != f[1] {
			p.Available = f[2]
		}
		l = append(l, p)
	}
	return l
}

// unigetRows reads UniGetUI's JSON. A package's id here names the manager behind it: npm/typescript.
// Those that have a list of their own are left out, and so are those that only read Windows' own lists.
func unigetRows(out string, without map[string]bool) ([]core.Package, error) {
	i := strings.IndexByte(out, '{')
	if i < 0 {
		return nil, errors.New("UniGetUI gave no answer")
	}
	var a struct {
		Status, Message string
		Packages        []struct{ Name, ID, Version, NewVersion, Manager string }
	}
	if err := json.NewDecoder(strings.NewReader(out[i:])).Decode(&a); err != nil {
		return nil, err
	}
	if a.Status != "" && a.Status != "success" {
		return nil, errors.New("UniGetUI: " + a.Message)
	}
	var l []core.Package
	for _, p := range a.Packages {
		switch m := strings.ToLower(p.Manager); {
		case p.ID == "" || m == "" || without[m]:
			continue
		case without != nil && slices.Contains([]string{"installer", "microsoftstore"}, strings.NewReplacer("-", "", " ", "").Replace(m)):
			continue
		}
		l = append(l, core.Package{Manager: "unigetui", ID: strings.ToLower(p.Manager) + "/" + p.ID, Name: p.Name, Version: p.Version, Available: p.NewVersion})
	}
	return l, nil
}

// unigetRuns reads the answer of "uniget status", which is no failure when nothing runs.
func unigetRuns(out string) bool {
	i := strings.IndexByte(out, '{')
	var a struct{ Running bool }
	return i >= 0 && json.NewDecoder(strings.NewReader(out[i:])).Decode(&a) == nil && a.Running
}

// chocoKeys reads which entries under Installed apps came with a package: Chocolatey notes them in
// a file named .registry.
func chocoKeys(b []byte) (keys []string) {
	var a struct {
		Keys []struct {
			Path string `xml:"KeyPath"`
		} `xml:"keys>key"`
	}
	if xml.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &a) != nil {
		return nil
	}
	for _, k := range a.Keys {
		if key := k.Path[strings.LastIndexByte(k.Path, '\\')+1:]; key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// arp stands before the key of an entry under Installed apps where an id is expected, as winget writes it.
const arp = `ARP\`

// entry is a program under Installed apps, or an app of the Store, with the ids that the list of
// apps has for it.
type entry struct {
	key, name, version string
	store              bool
	apps               []string
}

// sources says for each package which apps of the device it is, and adds the programs that no
// package manager knows. winget also recognizes what others installed, so Chocolatey's own notes
// (keys, by package) count first.
func sources(found []core.Package, entries []entry, keys map[string][]string) []core.Package {
	by := make([]string, len(entries))
	link := func(p *core.Package, fits func(entry) bool) (known bool) {
		for i, e := range entries {
			if !fits(e) {
				continue
			}
			if by[i] == "" || by[i] == p.Manager {
				by[i] = p.Manager
				p.Apps = append(p.Apps, e.apps...)
			} else {
				known = true
			}
		}
		return known && len(p.Apps) == 0
	}
	out := []core.Package{}
	for _, p := range found {
		if p.Manager == "chocolatey" {
			link(&p, func(e entry) bool {
				return !e.store && slices.ContainsFunc(keys[p.ID], func(k string) bool { return strings.EqualFold(k, e.key) })
			})
		}
		if p.Manager != "winget" {
			out = append(out, p)
		}
	}
	for _, p := range found {
		if p.Manager != "winget" {
			continue
		}
		start, cut := strings.CutSuffix(p.Name, "…")
		named := func(e entry) bool { return e.name == p.Name || cut && strings.HasPrefix(e.name, start) }
		fits := func(e entry) bool { return named(e) && e.version == p.Version }
		if !slices.ContainsFunc(entries, fits) { // two versions can be there side by side
			fits = named
		}
		if !link(&p, fits) {
			out = append(out, p)
		}
	}
	for i, e := range entries {
		if by[i] == "" && !e.store {
			out = append(out, core.Package{Manager: "manual", ID: arp + e.key, Name: e.name, Version: e.version, Apps: e.apps})
		}
	}
	return out
}

// newer puts the updates that were found into a list of what is installed.
func newer(l, updates []core.Package) []core.Package {
	at := map[string]string{}
	for _, u := range updates {
		at[strings.ToLower(u.ID)] = u.Available
	}
	for i := range l {
		if v := at[strings.ToLower(l[i].ID)]; v != "" && v != l[i].Version {
			l[i].Available = v
		}
	}
	return l
}

// lastLine is the end of what a program printed, which says best why it failed.
func lastLine(out string) string {
	lines := strings.FieldsFunc(out, func(r rune) bool { return r == '\n' || r == '\r' })
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.Trim(lines[i], " \t-\\|/█▒"); s != "" {
			if r := []rune(s); len(r) > 300 {
				s = string(r[:300])
			}
			return s
		}
	}
	return ""
}

// packageVersion is the version in a Store package's folder name, such as Name_1.2.3.0_x64__id.
func packageVersion(folder string) string {
	name := folder[strings.LastIndexAny(folder, `\/`)+1:]
	if f := strings.Split(name, "_"); len(f) > 1 {
		return f[1]
	}
	return ""
}

// compareVersions compares versions such as 1.10.2 number by number.
func compareVersions(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if c := cmp.Compare(n, m); c != 0 {
			return c
		}
	}
	return 0
}
