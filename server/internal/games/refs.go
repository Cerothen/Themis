package games

import (
	"archive/zip"
	"bytes"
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

// checkRefs checks the file references in HTML and CSS: relative, inside the package, no
// network, and matching an archive entry with exact case (packages made on Windows or macOS
// must load the same on Android). Script and asset paths built in JavaScript can't be checked here.
func checkRefs(files []file) error {
	have := map[string]bool{}
	lower := map[string]string{}
	for _, f := range files {
		have[f.name] = true
		lower[strings.ToLower(f.name)] = f.name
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
		for _, m := range re.FindAllSubmatch(f.data, -1) {
			ref := strings.TrimSpace(string(m[1]))
			l := strings.ToLower(ref)
			switch {
			case ref == "", strings.HasPrefix(l, "data:"), strings.HasPrefix(l, "blob:"), strings.HasPrefix(l, "javascript:"), strings.HasPrefix(l, "about:"),
				strings.Contains(ref, "${"), strings.Contains(ref, "{{"):
				continue
			case strings.HasPrefix(l, "http:"), strings.HasPrefix(l, "https:"), strings.HasPrefix(l, "//"):
				return invalid("%s refers to %s: games run offline, so every file must be in the package", f.name, ref)
			case strings.HasPrefix(ref, "/"):
				return invalid("%s refers to %s: use a relative path such as ./%s", f.name, ref, strings.TrimLeft(ref, "/"))
			}
			target := path.Join(path.Dir(f.name), ref)
			if strings.HasPrefix(target, "../") || target == ".." {
				return invalid("%s refers to %s, outside the package", f.name, ref)
			}
			if have[target] {
				continue
			}
			if real, ok := lower[strings.ToLower(target)]; ok {
				return invalid("%s refers to %s but the file is %s: names must match with exact case", f.name, ref, real)
			}
			return invalid("%s refers to %s, which is not in the package", f.name, ref)
		}
	}
	return nil
}

// checkPreload checks that every preloadAssets path is in the package, with exact case.
func checkPreload(m *Manifest, files []file) error {
	have := map[string]bool{}
	for _, f := range files {
		have[f.name] = true
	}
	for _, p := range m.PreloadAssets {
		if c := path.Clean(strings.TrimPrefix(p, "./")); !have[c] {
			return invalid("preloadAssets: %s is not in the package (names must match with exact case)", p)
		}
	}
	return nil
}
