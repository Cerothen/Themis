package rules

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif" // decoders for uploads
	_ "image/jpeg"
	"image/png"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// AvatarSide is the width and height of a stored profile picture, in pixels.
const AvatarSide = 256

// MaxAvatarUpload is the largest image accepted for a profile picture.
const MaxAvatarUpload = 8 << 20

// AvatarPNG turns an uploaded PNG, JPEG, GIF or WebP into a square AvatarSide PNG: the middle
// square of the picture, scaled. Re-encoding also drops any metadata, such as GPS tags.
func AvatarPNG(upload []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(upload))
	if err != nil {
		return nil, invalid("not a PNG, JPEG, GIF or WebP image")
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	if side < 16 {
		return nil, invalid("image is too small")
	}
	crop := image.Rect(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2, 0, 0)
	crop.Max = crop.Min.Add(image.Pt(side, side))
	dst := image.NewRGBA(image.Rect(0, 0, AvatarSide, AvatarSide))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SetAvatar stores a child's profile picture (already made by AvatarPNG) and returns its hash.
func (s *Service) SetAvatar(ctx context.Context, childID string, pngBytes []byte) (string, error) {
	if _, err := s.Child(ctx, childID); err != nil {
		return "", err
	}
	sum := sha256.Sum256(pngBytes)
	h := hex.EncodeToString(sum[:])
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO child_avatar (child_id, png, sha256, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (child_id) DO UPDATE SET png = excluded.png, sha256 = excluded.sha256, updated_at = excluded.updated_at`,
		childID, pngBytes, h, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return "", err
	}
	return h, s.bump(ctx)
}

// DeleteAvatar removes a child's profile picture.
func (s *Service) DeleteAvatar(ctx context.Context, childID string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM child_avatar WHERE child_id = ?`, childID); err != nil {
		return err
	}
	return s.bump(ctx)
}

// Avatar returns a child's profile picture as PNG, and its hash.
func (s *Service) Avatar(ctx context.Context, childID string) ([]byte, string, error) {
	var b []byte
	var h string
	err := s.DB.QueryRowContext(ctx, `SELECT png, sha256 FROM child_avatar WHERE child_id = ?`, childID).Scan(&b, &h)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return b, h, err
}
