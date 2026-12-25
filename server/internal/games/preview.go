package games

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // decoders for previews
	"os"
	"path"
	"path/filepath"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// The picture of a game where a child picks one. Devices always get this size, as a JPEG.
const (
	previewWidth  = 480
	previewHeight = 360
	// MaxPreview is the size of a preview file, uploaded or in a package.
	MaxPreview = 8 << 20
)

// previewJPEG keeps the middle 4 by 3 of a picture and encodes it anew, which also drops metadata.
func previewJPEG(b []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("is not a PNG, JPEG or WebP picture")
	}
	if len(b) > MaxPreview || cfg.Width < 16 || cfg.Height < 16 || cfg.Width*cfg.Height > 40_000_000 {
		return nil, errors.New("is too small or too large")
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("is not a PNG, JPEG or WebP picture")
	}
	r := src.Bounds()
	w, h := r.Dx(), r.Dy()
	if w*previewHeight > h*previewWidth {
		w = max(1, h*previewWidth/previewHeight)
	} else {
		h = max(1, w*previewHeight/previewWidth)
	}
	at := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2)
	dst := image.NewRGBA(image.Rect(0, 0, previewWidth, previewHeight))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}, draw.Over, nil)
	var out bytes.Buffer
	err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
	return out.Bytes(), err
}

// checkPreview forgets a preview that can't be shown, with a note.
func checkPreview(m *Manifest, files []file) {
	if m.Preview == "" {
		return
	}
	why := "is not in the package"
	name := path.Clean(m.Preview)
	for _, f := range files {
		if f.name != name {
			continue
		}
		if _, err := previewJPEG(f.data); err != nil {
			why = err.Error()
			break
		}
		m.Preview = name
		return
	}
	m.Notes = append(m.Notes, fmt.Sprintf("preview: %s %s", cut(m.Preview, 100), why))
	m.Preview = ""
}

// previewMark names the picture children see for a game: another picture has another mark. It is
// empty without one. A picture set by a parent comes before the one in the package.
func previewMark(own string, v Version) string {
	if own == "" && v.Manifest.Preview != "" {
		return v.PackageHash
	}
	return own
}

// ownPreviews are the marks of the pictures parents set, by game.
func ownPreviews(ctx context.Context, q querier) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT game_id, sha256 FROM custom_game_preview`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, sum string
		if err := rows.Scan(&id, &sum); err != nil {
			return nil, err
		}
		out[id] = sum
	}
	return out, rows.Err()
}

// Preview is the picture of a game as a JPEG.
func (s *Store) Preview(ctx context.Context, id string) ([]byte, error) {
	var b []byte
	err := s.DB.QueryRowContext(ctx, `SELECT jpeg FROM custom_game_preview WHERE game_id = ?`, id).Scan(&b)
	if !errors.Is(err, sql.ErrNoRows) {
		return b, err
	}
	v, err := active(ctx, s.DB, id)
	if err != nil {
		return nil, err
	}
	if v.Manifest.Preview == "" {
		return nil, ErrNotFound
	}
	if b, err = os.ReadFile(filepath.Join(s.unpackedDir(id, v.Version), filepath.FromSlash(v.Manifest.Preview))); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return previewJPEG(b)
}

// SetPreview keeps a parent's picture for a game, whatever its versions bring.
func (s *Store) SetPreview(ctx context.Context, id string, upload []byte) error {
	b, err := previewJPEG(upload)
	if err != nil {
		return invalid("the file %v", err)
	}
	if _, err := active(ctx, s.DB, id); err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO custom_game_preview (game_id, jpeg, sha256, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (game_id) DO UPDATE SET jpeg = excluded.jpeg, sha256 = excluded.sha256, updated_at = excluded.updated_at`,
		id, b, hex.EncodeToString(sum[:]), now()); err != nil {
		return err
	}
	s.changed(ctx)
	return nil
}

// ResetPreview goes back to the picture in the package, if it has one.
func (s *Store) ResetPreview(ctx context.Context, id string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM custom_game_preview WHERE game_id = ?`, id); err != nil {
		return err
	}
	s.changed(ctx)
	return nil
}
