package games

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Limits on a package.
const (
	MaxPackage  = 20 << 20 // uploaded .tar bytes
	MaxUnpacked = 15 << 20 // sum of file sizes
	MaxFiles    = 1000
	// DefaultMinSeconds is the default rate limit between rewarded puzzles.
	DefaultMinSeconds = 10
)

var (
	ErrNotFound   = errors.New("no such game or version")
	ErrReferenced = errors.New("rounds were played with this version; deleting it means they are replayed with the active one, which has to be confirmed")
	ErrLast       = errors.New("this is the last version of a game with played rounds; it is kept so they can be replayed")
	ErrBuiltin    = errors.New("this version comes with the installed server and stays; leave the game out of the earnings and game lists instead")
	ErrConflict   = errors.New("this game id and version were already uploaded with different content; raise the version")
)

// Store is safe for concurrent use.
type Store struct {
	DB  *sql.DB
	Dir string // dataDir/games
	// Changed is called after anything tablets need changes (packages or child settings).
	Changed func(ctx context.Context)
	key     []byte
}

// New prepares dir and the replay URL key.
func New(db *sql.DB, dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "unpacked"), 0o750); err != nil {
		return nil, err
	}
	key, err := loadKey(filepath.Join(dir, "replay.key"))
	if err != nil {
		return nil, err
	}
	return &Store{DB: db, Dir: dir, key: key}, nil
}

func (s *Store) changed(ctx context.Context) {
	if s.Changed != nil {
		s.Changed(ctx)
	}
}

// file is one regular file of a package after the wrapper folder is stripped.
type file struct {
	name string
	data []byte
}

// Unpack reads and checks an uploaded package. It returns the manifest and files.
func Unpack(b []byte) (*Manifest, []file, error) {
	files, err := readArchive(b)
	if err != nil {
		return nil, nil, err
	}
	var manifest, index []byte
	seen := map[string]bool{}
	for _, f := range files {
		if seen[f.name] {
			return nil, nil, invalid("%s appears twice in the archive", f.name)
		}
		seen[f.name] = true
		switch f.name {
		case "manifest.json":
			manifest = f.data
		case "index.html":
			index = f.data
		}
	}
	if manifest == nil {
		return nil, nil, invalid("manifest.json is missing (put it at the top of the archive or in one folder)")
	}
	if index == nil {
		return nil, nil, invalid("index.html is missing")
	}
	m, err := ParseManifest(manifest)
	if err != nil {
		return nil, nil, err
	}
	noteRefs(m, files)
	checkPreview(m, files)
	return m, files, nil
}

// cleanName turns an archive path into a clean relative one, or reports it unsafe.
func cleanName(n string) (string, bool) {
	if strings.ContainsAny(n, "\\\x00") || strings.HasPrefix(n, "/") {
		return "", false
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return "", false
		}
	}
	c := path.Clean("/" + n)[1:]
	return c, true
}

// stripWrapper removes one top folder shared by every file when manifest.json is not at the top.
func stripWrapper(files []file) []file {
	for _, f := range files {
		if f.name == "manifest.json" {
			return files
		}
	}
	top := ""
	for _, f := range files {
		i := strings.IndexByte(f.name, '/')
		if i < 0 {
			return files
		}
		if top == "" {
			top = f.name[:i+1]
		} else if !strings.HasPrefix(f.name, top) {
			return files
		}
	}
	out := make([]file, len(files))
	for i, f := range files {
		out[i] = file{strings.TrimPrefix(f.name, top), f.data}
	}
	return out
}

// Version is one stored package.
type Version struct {
	GameID       string   `json:"gameId"`
	Version      string   `json:"version"`
	PackageHash  string   `json:"packageHash" doc:"SHA-256 of the .tar bytes as stored"`
	Size         int64    `json:"size"`
	UnpackedSize int64    `json:"unpackedSize"`
	Files        int      `json:"files"`
	UploadedAt   string   `json:"uploadedAt" format:"date-time"`
	Active       bool     `json:"active" doc:"The one devices get"`
	Own          bool     `json:"own" doc:"Came with a server release, not uploaded"`
	Shipped      bool     `json:"shipped" doc:"The one the installed server brings; can't be deleted"`
	Sessions     int      `json:"sessions" doc:"Played rounds that refer to it. Deleting it means they are replayed with the active version"`
	Manifest     Manifest `json:"manifest"`
}

// Game is a package id with its versions: the active one first, then the newest upload.
type Game struct {
	ID       string    `json:"id"`
	Key      string    `json:"key" doc:"Its key in the list of games"`
	Builtin  bool      `json:"builtin" doc:"A game of the server; uploaded versions may replace it"`
	Name     string    `json:"name" doc:"From the active version"`
	Versions []Version `json:"versions"`
	Preview  string    `json:"preview,omitempty" doc:"Changes with its picture; missing when it has none"`
	// PreviewOwn tells a parent's picture from the one in the package.
	PreviewOwn bool `json:"previewOwn" doc:"The picture was uploaded, not taken from the package"`
	// Permissions as decided by a parent, and what the active version still waits for.
	Allowed   map[string]bool `json:"allowed" doc:"Decisions by permission name, or internet:<host>"`
	Undecided []string        `json:"undecided" doc:"Asked for by the active version, off until decided"`
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// Path of a stored package.
func (s *Store) Path(hash string) string { return filepath.Join(s.Dir, hash+".tar") }

func (s *Store) unpackedDir(id, version string) string {
	return filepath.Join(s.Dir, "unpacked", id, version)
}

// Add checks and stores an uploaded package and makes it the version devices get. The versions
// before it stay. The same package uploaded again is accepted as is.
func (s *Store) Add(ctx context.Context, b []byte, guardianID string) (*Version, error) {
	v, err := s.add(ctx, b, guardianID, false)
	if err != nil {
		return nil, err
	}
	return s.Activate(ctx, v.GameID, v.Version)
}

// Activate makes a stored version the one devices get.
func (s *Store) Activate(ctx context.Context, id, version string) (*Version, error) {
	if _, err := s.Version(ctx, id, version); err != nil {
		return nil, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE custom_game SET active_version = ? WHERE id = ?`, version, id); err != nil {
		return nil, err
	}
	if err := s.settle(ctx, id); err != nil {
		return nil, err
	}
	s.changed(ctx)
	return s.Version(ctx, id, version)
}

// settle gives the game's entry in the lists the grades and kind of its active version.
func (s *Store) settle(ctx context.Context, id string) error {
	v, err := active(ctx, s.DB, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil // it went with its last version
		}
		return err
	}
	lo, hi := gradeRange(v.Manifest.SupportedGrades)
	_, err = s.DB.ExecContext(ctx, `UPDATE game SET grade_min = ?, grade_max = ?, arcade = ? WHERE custom_game_id = ? AND (grade_min <> ? OR grade_max <> ? OR arcade <> ?)`,
		lo, hi, v.Manifest.Arcade(), id, lo, hi, v.Manifest.Arcade())
	return err
}

// active is the version of a game devices get.
func active(ctx context.Context, q querier, id string) (*Version, error) {
	v, err := scanVersion(q.QueryRowContext(ctx, `SELECT `+versionCols+versionFrom+` WHERE v.game_id = ?`+versionOrder+` LIMIT 1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &v, err
}

// Export is a version as a .zip that can be changed and uploaded again, with a name for the file.
func (s *Store) Export(ctx context.Context, id, version string) (name string, b []byte, err error) {
	v, err := s.Version(ctx, id, version)
	if err != nil {
		return "", nil, err
	}
	raw, err := os.ReadFile(s.Path(v.PackageHash))
	if err != nil {
		return "", nil, err
	}
	files, err := readArchive(raw)
	if err != nil {
		return "", nil, err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			return "", nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return "", nil, err
		}
	}
	if err := z.Close(); err != nil {
		return "", nil, err
	}
	return id + "-" + unsafeName.ReplaceAllString(version, "_") + ".zip", buf.Bytes(), nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func (s *Store) add(ctx context.Context, b []byte, guardianID string, own bool) (*Version, error) {
	m, files, err := Unpack(b)
	if err != nil {
		return nil, err
	}
	if IsBuiltin(m.ID) && !own {
		// A changed copy of a built-in game takes its place, under the same id.
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM custom_game WHERE id = ?`, m.ID).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, invalid("ids starting with %q are the server's own games, and there is none called %q", builtinPrefix, m.ID)
		}
	}
	if !own {
		if b, err = pack(files); err != nil {
			return nil, err
		}
	}
	sum := sha256.Sum256(b)
	hash := hex.EncodeToString(sum[:])
	var have string
	err = s.DB.QueryRowContext(ctx, `SELECT package_hash FROM custom_game_version WHERE game_id = ? AND version = ?`, m.ID, m.Version).Scan(&have)
	if err == nil && have != hash {
		return nil, ErrConflict
	}
	if err == nil && s.unpacked(m.ID, m.Version) {
		return s.Version(ctx, m.ID, m.Version)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err := writeFile(s.Path(hash), b); err != nil {
		return nil, err
	}
	dir := s.unpackedDir(m.ID, m.Version)
	_ = os.RemoveAll(dir)
	unpacked := 0
	for _, f := range files {
		dst := filepath.Join(dir, filepath.FromSlash(f.name))
		if !strings.HasPrefix(dst, dir+string(filepath.Separator)) {
			return nil, invalid("unsafe path %q", f.name)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, f.data, 0o640); err != nil {
			return nil, err
		}
		unpacked += len(f.data)
	}
	mj, _ := json.Marshal(m)
	var by any
	if guardianID != "" {
		by = guardianID
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO custom_game (id, created_at) VALUES (?, ?) ON CONFLICT (id) DO NOTHING`, m.ID, now()); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO custom_game_version (game_id, version, package_hash, size, unpacked_size, files, manifest_json, uploaded_at, uploaded_by, own)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (game_id, version) DO UPDATE SET deleted_at = ''`, m.ID, m.Version, hash, len(b), unpacked, len(files), string(mj), now(), by, own); err != nil {
		return nil, err
	}
	// The learning pages list it like any other game. One that must be heard starts with free
	// skips: a device's voice doesn't say every word clearly.
	lo, hi := gradeRange(m.SupportedGrades)
	kind := "custom"
	if IsBuiltin(m.ID) {
		kind = "builtin"
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO game (id, name, type, key, category, grade_min, grade_max, custom_game_id, free_skips, arcade) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET custom_game_id = excluded.custom_game_id`,
		ids.New(), m.Name, kind, KeyOf(m.ID), kind, lo, hi, m.ID, m.RequiresAudio, m.Arcade()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.changed(ctx)
	return s.Version(ctx, m.ID, m.Version)
}

// gradeRange turns a manifest's grades (JK, SK, G1..G8) into numbers (-1..8).
func gradeRange(grades []string) (int, int) {
	lo, hi := 8, -1
	for _, g := range grades {
		n := -1
		switch g {
		case "JK":
		case "SK":
			n = 0
		default:
			v, err := strconv.Atoi(strings.TrimPrefix(g, "G"))
			if err != nil {
				continue
			}
			n = v
		}
		lo, hi = min(lo, n), max(hi, n)
	}
	if lo > hi {
		return -1, 8
	}
	return lo, hi
}

func writeFile(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

const versionCols = `v.game_id, v.version, v.package_hash, v.size, v.unpacked_size, v.files, v.uploaded_at, v.manifest_json,
	(SELECT count(*) FROM custom_game_session x WHERE x.game_id = v.game_id AND x.version = v.version), v.own, v.shipped,
	v.version = CASE WHEN EXISTS (SELECT 1 FROM custom_game_version a WHERE a.game_id = c.id AND a.version = c.active_version AND a.deleted_at = '') THEN c.active_version
		ELSE (SELECT a.version FROM custom_game_version a WHERE a.game_id = c.id AND a.deleted_at = '' ORDER BY a.shipped DESC, a.own DESC, a.uploaded_at DESC, a.rowid DESC LIMIT 1) END AS active`

const (
	versionFrom = ` FROM custom_game_version v JOIN custom_game c ON c.id = v.game_id AND v.deleted_at = ''`
	// The active version first. Without a chosen one that is the server's own, or the newest.
	versionOrder = ` ORDER BY v.game_id, active DESC, v.uploaded_at DESC, v.rowid DESC`
)

func scanVersion(r interface{ Scan(...any) error }) (Version, error) {
	var v Version
	var mj string
	err := r.Scan(&v.GameID, &v.Version, &v.PackageHash, &v.Size, &v.UnpackedSize, &v.Files, &v.UploadedAt, &mj, &v.Sessions, &v.Own, &v.Shipped, &v.Active)
	if err == nil {
		err = json.Unmarshal([]byte(mj), &v.Manifest)
		v.Manifest.MinChrome = MinChrome(v.Manifest.EcmaVersion)
	}
	return v, err
}

// Version returns one stored version that wasn't deleted.
func (s *Store) Version(ctx context.Context, id, version string) (*Version, error) {
	v, err := scanVersion(s.DB.QueryRowContext(ctx, `SELECT `+versionCols+versionFrom+` WHERE v.game_id = ? AND v.version = ?`, id, version))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &v, err
}

// List returns every game with its versions, the active one first.
func (s *Store) List(ctx context.Context) ([]Game, error) {
	allowed, err := s.allowed(ctx)
	if err != nil {
		return nil, err
	}
	previews, err := ownPreviews(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+versionCols+versionFrom+versionOrder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Game{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != v.GameID {
			a := allowed[v.GameID]
			out = append(out, Game{ID: v.GameID, Key: KeyOf(v.GameID), Builtin: IsBuiltin(v.GameID), Name: v.Manifest.Name, Allowed: a, Undecided: v.Manifest.Undecided(a),
				Preview: previewMark(previews[v.GameID], v), PreviewOwn: previews[v.GameID] != ""})
		}
		out[len(out)-1].Versions = append(out[len(out)-1].Versions, v)
	}
	return out, rows.Err()
}

func (s *Store) allowed(ctx context.Context) (map[string]Allowed, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, allowed_json FROM custom_game`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Allowed{}
	for rows.Next() {
		var id, j string
		if err := rows.Scan(&id, &j); err != nil {
			return nil, err
		}
		a := Allowed{}
		if err := json.Unmarshal([]byte(j), &a); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}

// Allow records a parent's decisions about a game's permissions; the ones not named stay as they are.
func (s *Store) Allow(ctx context.Context, id string, decided Allowed) error {
	for k := range decided {
		name, host, isHost := strings.Cut(k, ":")
		if !slices.Contains(known, name) || (name == Internet) != isHost || (isHost && !hostRe.MatchString(host)) {
			return invalid("%q is not a permission", k)
		}
	}
	b, _ := json.Marshal(decided)
	r, err := s.DB.ExecContext(ctx, `UPDATE custom_game SET allowed_json = json_patch(allowed_json, ?) WHERE id = ?`, string(b), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.changed(ctx)
	return nil
}

// Delete removes a version. One with played rounds needs played: its row stays for them, without
// its files, and they are replayed with the active version. The last version of a game stays while
// the game has rounds; otherwise the game goes with it.
func (s *Store) Delete(ctx context.Context, id, version string, played bool) error {
	v, err := s.Version(ctx, id, version)
	if err != nil {
		return err
	}
	if v.Shipped {
		return ErrBuiltin
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE custom_game_version SET deleted_at = ? WHERE game_id = ? AND version = ?`, now(), id, version); err != nil {
		return err
	}
	// Counted inside the transaction: a round may have arrived meanwhile.
	var rounds, gameRounds, left, sameHash int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM custom_game_session WHERE game_id = ?1 AND version = ?2), (SELECT count(*) FROM custom_game_session WHERE game_id = ?1),
		(SELECT count(*) FROM custom_game_version WHERE game_id = ?1 AND deleted_at = ''), (SELECT count(*) FROM custom_game_version WHERE package_hash = ?3 AND deleted_at = '')`,
		id, version, v.PackageHash).Scan(&rounds, &gameRounds, &left, &sameHash); err != nil {
		return err
	}
	switch {
	case left == 0 && gameRounds > 0:
		return ErrLast
	case rounds > 0 && !played:
		return ErrReferenced
	case left == 0:
		_, err = tx.ExecContext(ctx, `DELETE FROM custom_game WHERE id = ?`, id)
	case rounds == 0:
		_, err = tx.ExecContext(ctx, `DELETE FROM custom_game_version WHERE game_id = ? AND version = ?`, id, version)
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if sameHash == 0 {
		_ = os.Remove(s.Path(v.PackageHash))
	}
	_ = os.RemoveAll(s.unpackedDir(id, version))
	if err := s.settle(ctx, id); err != nil {
		return err
	}
	s.changed(ctx)
	return nil
}
