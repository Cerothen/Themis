package games

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// Archives are told apart by their first bytes: names and content types are often wrong.
var (
	zipMagic   = []byte("PK\x03\x04")
	gzipMagic  = []byte("\x1f\x8b")
	bzip2Magic = []byte("BZh")
	zstdMagic  = []byte("\x28\xb5\x2f\xfd")
	xzMagic    = []byte("\xfd7zXZ\x00")
)

// maxWindow is the most memory a compressed file may make the server set aside.
const maxWindow = 128 << 20

// readArchive returns the files of an uploaded package: a .tar, plain or compressed with gzip,
// zstd, xz or bzip2, or a .zip of the files or of one such archive. Regular files and folders
// only, no absolute or parent paths, one wrapper folder stripped, size and count capped.
func readArchive(b []byte) ([]file, error) {
	files, err := entries(b, 0)
	return stripWrapper(files), err
}

// entries opens at most a .zip, a compressed file and the .tar in it.
func entries(b []byte, depth int) ([]file, error) {
	if len(b) > MaxPackage {
		return nil, invalid("package is larger than %d MB", MaxPackage>>20)
	}
	if depth > 2 {
		return nil, invalid("too many archives inside each other")
	}
	var r io.Reader
	var err error
	switch in := bytes.NewReader(b); {
	case bytes.HasPrefix(b, zipMagic):
		return zipEntries(b, depth)
	case bytes.HasPrefix(b, gzipMagic):
		r, err = gzip.NewReader(in)
	case bytes.HasPrefix(b, bzip2Magic):
		r = bzip2.NewReader(in)
	case bytes.HasPrefix(b, zstdMagic):
		var d *zstd.Decoder
		if d, err = zstd.NewReader(in, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(maxWindow)); err == nil {
			defer d.Close()
			r = d
		}
	case bytes.HasPrefix(b, xzMagic):
		r, err = xz.NewReader(in)
	default:
		return tarEntries(b)
	}
	if err == nil {
		b, err = io.ReadAll(io.LimitReader(r, MaxPackage+1))
	}
	if err != nil {
		return nil, invalid("the compressed file is damaged: %v", err)
	}
	return entries(b, depth+1)
}

func tarEntries(b []byte) ([]file, error) {
	tr := tar.NewReader(bytes.NewReader(b))
	var c collector
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return c.files, nil
		}
		if err != nil {
			return nil, invalid("not an archive Themis can read (.zip, .tar, .tar.gz, .tar.zst, .tar.xz or .tar.bz2): %v", err)
		}
		switch h.Typeflag {
		case tar.TypeDir, tar.TypeXGlobalHeader, tar.TypeXHeader:
			if _, ok := cleanName(h.Name); !ok {
				return nil, invalid("unsafe path in archive: %q", h.Name)
			}
			continue
		case tar.TypeReg, tar.TypeRegA:
		default:
			return nil, invalid("%s: only plain files and folders are allowed (no links or devices)", h.Name)
		}
		if err := c.add(h.Name, h.Size, tr); err != nil {
			return nil, err
		}
	}
}

func zipEntries(b []byte, depth int) ([]file, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, invalid("not a valid .zip: %v", err)
	}
	var c collector
	for _, f := range zr.File {
		// Older Windows tools write folders with a backslash.
		name := strings.ReplaceAll(f.Name, "\\", "/")
		mode := f.Mode()
		if mode.IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if !mode.IsRegular() {
			return nil, invalid("%s: only plain files and folders are allowed (no links or devices)", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, invalid("reading %s: %v", f.Name, err)
		}
		err = c.add(name, int64(min(f.UncompressedSize64, MaxPackage+1)), rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
	}
	if len(c.files) == 1 && path.Base(c.files[0].name) != "manifest.json" && isArchive(c.files[0].name) {
		return entries(c.files[0].data, depth+1)
	}
	return c.files, nil
}

func isArchive(name string) bool {
	name = strings.ToLower(name)
	return strings.Contains(name, ".tar") || slices.Contains([]string{".zip", ".tgz", ".tzst", ".txz", ".tbz2"}, path.Ext(name))
}

// collector keeps a package's files within the limits.
type collector struct {
	files []file
	total int64
}

func (c *collector) add(raw string, size int64, r io.Reader) error {
	name, ok := cleanName(raw)
	if !ok {
		return invalid("unsafe path in archive: %q", raw)
	}
	base := path.Base(name)
	if name == "" || base == ".DS_Store" || strings.HasPrefix(base, "._") || strings.HasPrefix(name, "__MACOSX/") {
		return nil // macOS litter
	}
	if c.total += size; size < 0 || c.total > MaxUnpacked {
		return invalid("package unpacks to more than %d MB", MaxUnpacked>>20)
	}
	if len(c.files) >= MaxFiles {
		return invalid("package has more than %d files", MaxFiles)
	}
	data, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return invalid("reading %s: %v", raw, err)
	}
	c.files = append(c.files, file{name, data})
	return nil
}

// pack writes files as the .tar that is stored and that devices download. Order, times and owners
// are left out, so the same files give the same hash however they were uploaded.
func pack(files []file) ([]byte, error) {
	files = slices.SortedFunc(slices.Values(files), func(a, b file) int { return strings.Compare(a.name, b.name) })
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, f := range files {
		if err := w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: f.name, Mode: 0o644, Size: int64(len(f.data))}); err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := w.Close()
	return buf.Bytes(), err
}
