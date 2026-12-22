// Package updater finds newer releases of the server and installs them. Where the server
// may write its own program it replaces it and starts again; as an installed service it
// asks a small helper that runs as root. Every download is checked against the
// checksums published with the release.
package updater

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/version"
)

const (
	sumsName   = "checksums.txt"
	maxArchive = 300 << 20
)

// Errors with a code of their own; the web app translates it.
var (
	ErrPrivate = errors.New("no_releases: the release list was not found; the repository may still be private")
	ErrNewest  = errors.New("no_newer_release: there is nothing newer to install")
	ErrOlder   = errors.New("older_release: an older version can't read this database; restore a backup with it instead")
	ErrBusy    = errors.New("update_running: an update is already being installed")
)

// Release is one published release.
type Release struct {
	Version    string    `json:"version"`
	URL        string    `json:"url" doc:"Its page"`
	Notes      string    `json:"notes"`
	Prerelease bool      `json:"prerelease"`
	Published  time.Time `json:"published"`
	assets     map[string]string
}

// valid reports whether v names a server release (not a development build).
func valid(v string) bool {
	return strings.HasPrefix(v, "s") && !strings.HasSuffix(v, "-dev") && version.Number(v) > 0
}

func newer(a, b string) bool { return version.Number(a) > version.Number(b) }

// secure refuses plain http, except on this machine: the checksums come the same way as the program.
func secure(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme == "https" || u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%s is not an https address", raw)
}

func get(ctx context.Context, c *http.Client, raw string, max int64) ([]byte, error) {
	if err := secure(raw); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "server/"+version.Version)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// A redirect must not lead to plain http either.
	if err := secure(resp.Request.URL.String()); err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrPrivate
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", resp.Request.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err == nil && int64(len(b)) > max {
		err = fmt.Errorf("%s is larger than %d MB", path.Base(resp.Request.URL.Path), max>>20)
	}
	return b, err
}

// Fetch reads the published server releases, newest first. The list has the format of
// GitHub's API, which Gitea and Forgejo use too.
func Fetch(ctx context.Context, c *http.Client, list string) ([]Release, error) {
	b, err := get(ctx, c, list, 8<<20)
	if err != nil {
		return nil, err
	}
	var in []struct {
		Tag        string    `json:"tag_name"`
		URL        string    `json:"html_url"`
		Body       string    `json:"body"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
		Published  time.Time `json:"published_at"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("reading the release list: %w", err)
	}
	out := []Release{}
	for _, g := range in {
		if g.Draft || !valid(g.Tag) {
			continue
		}
		r := Release{Version: g.Tag, URL: g.URL, Notes: g.Body, Prerelease: g.Prerelease, Published: g.Published, assets: map[string]string{}}
		for _, a := range g.Assets {
			r.assets[a.Name] = a.URL
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Release) int {
		if newer(a.Version, b.Version) {
			return -1
		}
		return 1
	})
	return out, nil
}

// Newest is the first release of a sorted list, without previews unless they are wanted.
func Newest(rels []Release, previews bool) *Release {
	for i := range rels {
		if previews || !rels[i].Prerelease {
			return &rels[i]
		}
	}
	return nil
}

// download fetches a file of the release and checks it against the release's checksums.
func (r *Release) download(ctx context.Context, c *http.Client, name string) ([]byte, error) {
	if r.assets[name] == "" || r.assets[sumsName] == "" {
		return nil, fmt.Errorf("release %s has no %s with checksums", r.Version, name)
	}
	sums, err := get(ctx, c, r.assets[sumsName], 1<<20)
	if err != nil {
		return nil, err
	}
	want := ""
	for lines := bufio.NewScanner(bytes.NewReader(sums)); lines.Scan(); {
		if f := strings.Fields(lines.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = strings.ToLower(f[0])
		}
	}
	if len(want) != 64 {
		return nil, fmt.Errorf("%s has no checksum for %s", sumsName, name)
	}
	b, err := get(ctx, c, r.assets[name], maxArchive)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != want {
		return nil, fmt.Errorf("the checksum of %s is wrong; nothing was installed", name)
	}
	return b, nil
}
