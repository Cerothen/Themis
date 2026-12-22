package games

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
)

// FromZip returns the one .tar inside a .zip (spec 2.0 lets packages be shared wrapped in a
// .zip); other bytes are returned as they are. packageHash is taken from the .tar.
func FromZip(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, []byte("PK\x03\x04")) {
		return b, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, invalid("not a valid .zip: %v", err)
	}
	var tars []*zip.File
	for _, f := range zr.File {
		base := path.Base(f.Name)
		if strings.HasSuffix(strings.ToLower(f.Name), ".tar") && !strings.HasPrefix(f.Name, "__MACOSX/") && !strings.HasPrefix(base, "._") {
			tars = append(tars, f)
		}
	}
	if len(tars) != 1 {
		return nil, invalid("a .zip must hold exactly one .tar package (found %d)", len(tars))
	}
	if tars[0].UncompressedSize64 > MaxPackage {
		return nil, invalid("package is larger than %d MB", MaxPackage>>20)
	}
	rc, err := tars[0].Open()
	if err != nil {
		return nil, invalid("reading %s: %v", tars[0].Name, err)
	}
	defer rc.Close()
	out, err := io.ReadAll(io.LimitReader(rc, MaxPackage+1))
	if err != nil {
		return nil, invalid("reading %s: %v", tars[0].Name, err)
	}
	if len(out) > MaxPackage {
		return nil, invalid("package is larger than %d MB", MaxPackage>>20)
	}
	return out, nil
}

var (
	htmlRef = regexp.MustCompile(`(?i)\s(?:src|href)\s*=\s*["']([^"'#?]+)`)
	cssRef  = regexp.MustCompile(`(?i)url\(\s*["']?([^"')#?]+)`)
)

// noteRefs lists file references in HTML and CSS that won't load: absolute, outside the package,
// missing, or differing only in case (packages made on Windows or macOS must load the same on
// Android). Paths built in JavaScript can't be seen here.
func noteRefs(m *Manifest, files []file) {
	have := map[string]bool{}
	lower := map[string]string{}
	for _, f := range files {
		have[f.name] = true
		lower[strings.ToLower(f.name)] = f.name
	}
	note := func(f string, a ...any) {
		if len(m.Notes) < 50 {
			m.Notes = append(m.Notes, fmt.Sprintf(f, a...))
		}
	}
	for _, f := range files {
		var re *regexp.Regexp
		switch strings.ToLower(path.Ext(f.name)) {
		case ".html", ".htm":
			re = htmlRef
		case ".css":
			re = cssRef
		default:
			continue
		}
		for _, x := range re.FindAllSubmatch(f.data, -1) {
			ref := strings.TrimSpace(string(x[1]))
			l := strings.ToLower(ref)
			scheme, _, hasScheme := strings.Cut(l, ":")
			switch {
			case ref == "", strings.Contains(ref, "${"), strings.Contains(ref, "{{"):
				continue
			case strings.HasPrefix(l, "//"), hasScheme && (scheme == "http" || scheme == "https"):
				if _, hosts := m.Granted(allowAll(m)); len(hosts) == 0 {
					note("%s refers to %s, but the game doesn't ask for internet access", f.name, ref)
				}
				continue
			case hasScheme:
				continue // data:, blob:, about:
			case strings.HasPrefix(ref, "/"):
				note("%s refers to %s: use a relative path such as ./%s", f.name, ref, strings.TrimLeft(ref, "/"))
				continue
			}
			target := path.Join(path.Dir(f.name), ref)
			if have[target] {
				continue
			}
			if real, ok := lower[strings.ToLower(target)]; ok {
				note("%s refers to %s but the file is %s: names must match with exact case", f.name, ref, real)
			} else {
				note("%s refers to %s, which is not in the package", f.name, ref)
			}
		}
	}
}

// allowAll answers yes to everything a game asks for.
func allowAll(m *Manifest) Allowed {
	a := Allowed{}
	for _, k := range m.Undecided(nil) {
		a[k] = true
	}
	return a
}
