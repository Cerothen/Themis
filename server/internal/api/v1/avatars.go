package v1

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
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
)

// avatarSide is the width and height of a stored profile picture.
const avatarSide = 256

// Image is a picture response.
type Image struct {
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Body         []byte
}

func imageResponse(types ...string) map[string]*huma.Response {
	c := map[string]*huma.MediaType{}
	for _, t := range types {
		c[t] = &huma.MediaType{}
	}
	return map[string]*huma.Response{"200": {Description: "The image", Content: c}}
}

// decodePicture reads an upload of a sensible size.
func decodePicture(upload []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(upload))
	if err != nil {
		return nil, unprocessable("not a PNG, JPEG, GIF or WebP image")
	}
	if cfg.Width < 16 || cfg.Height < 16 || cfg.Width*cfg.Height > 60_000_000 {
		return nil, unprocessable("the image is too small or too large")
	}
	src, _, err := image.Decode(bytes.NewReader(upload))
	if err != nil {
		return nil, unprocessable("not a PNG, JPEG, GIF or WebP image")
	}
	return src, nil
}

// avatarPNG crops an uploaded picture to its middle square and re-encodes it,
// which also drops metadata such as GPS tags.
func avatarPNG(upload []byte) ([]byte, error) {
	src, err := decodePicture(upload)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2, 0, 0)
	crop.Max = crop.Min.Add(image.Pt(side, side))
	dst := image.NewRGBA(image.Rect(0, 0, avatarSide, avatarSide))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Avatar returns a child's profile picture.
func (d *Deps) Avatar(ctx context.Context, childID string) (*Image, error) {
	var b []byte
	err := d.DB.QueryRowContext(ctx, `SELECT png FROM child_avatar WHERE child_id = ?`, childID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, huma.Error404NotFound("no profile picture")
	}
	return &Image{ContentType: "image/png", CacheControl: "private, no-cache", Body: b}, err
}

func registerAvatars(api huma.API, d *Deps) {
	tags := []string{"Children"}
	can := func(ctx context.Context, perm, id string) error {
		p := auth.FromContext(ctx)
		if err := auth.Require(p, perm); err != nil {
			return crud.Err(err)
		}
		return crud.Err(d.canSeeChild(p, id))
	}
	huma.Register(api, huma.Operation{OperationID: "get-child-avatar", Method: http.MethodGet, Path: Prefix + "/children/{id}/avatar", Tags: tags, Summary: "A child's profile picture (256 x 256 PNG)", Responses: imageResponse("image/png")},
		func(ctx context.Context, in *idPath) (*Image, error) {
			if err := can(ctx, "children.view", in.ID); err != nil {
				return nil, err
			}
			return d.Avatar(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-child-avatar", Method: http.MethodPut, Path: Prefix + "/children/{id}/avatar", Tags: tags, Summary: "Set a child's profile picture (PNG, JPEG, GIF or WebP; the middle square is kept)", DefaultStatus: http.StatusNoContent, MaxBodyBytes: 8 << 20},
		func(ctx context.Context, in *struct {
			ID      string `path:"id"`
			RawBody []byte `contentType:"application/octet-stream"`
		}) (*struct{}, error) {
			if err := can(ctx, "children.edit", in.ID); err != nil {
				return nil, err
			}
			b, err := avatarPNG(in.RawBody)
			if err != nil {
				return nil, err
			}
			sum := sha256.Sum256(b)
			if _, err := d.DB.ExecContext(ctx, `INSERT INTO child_avatar (child_id, png, sha256, updated_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (child_id) DO UPDATE SET png = excluded.png, sha256 = excluded.sha256, updated_at = excluded.updated_at`,
				in.ID, b, hex.EncodeToString(sum[:]), entity.Timestamp(d.Now())); err != nil {
				return nil, crud.Err(err)
			}
			if _, err := d.DB.ExecContext(ctx, `UPDATE child SET avatar_kind = 'png' WHERE id = ?`, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "child.avatar_set", "child/"+in.ID, nil)
			d.Changed(ctx, "child", in.ID)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-child-avatar", Method: http.MethodDelete, Path: Prefix + "/children/{id}/avatar", Tags: tags, Summary: "Go back to the symbol instead of a picture", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if err := can(ctx, "children.edit", in.ID); err != nil {
				return nil, err
			}
			if _, err := d.DB.ExecContext(ctx, `DELETE FROM child_avatar WHERE child_id = ?`, in.ID); err != nil {
				return nil, err
			}
			if _, err := d.DB.ExecContext(ctx, `UPDATE child SET avatar_kind = 'symbol' WHERE id = ?`, in.ID); err != nil {
				return nil, err
			}
			d.Changed(ctx, "child", in.ID)
			return nil, nil
		})
}
