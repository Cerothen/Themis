package v1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"regexp"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/image/draw"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/policy"
)

// logoSide is the width and height of a stored logo.
const logoSide = 512

const (
	brandingKey = "branding"
	logoKey     = "branding.logo"
)

// BrandingSettings are what a household or organization puts in place of the
// product's own name and looks (Settings > Branding). Empty is the product's own.
type BrandingSettings struct {
	Name      string            `json:"name" maxLength:"60"`
	ShortName string            `json:"shortName" maxLength:"20" doc:"Under the icon of the installed web app"`
	Color     string            `json:"color" maxLength:"7" doc:"#rrggbb: buttons and links, in every theme"`
	LoginText string            `json:"loginText" maxLength:"500" doc:"Shown on the sign-in page, to anybody who opens it"`
	Pages     map[string]string `json:"pages" doc:"Other names for pages of the menu, by page id"`
}

// Branding is what everybody sees, signed in or not.
type Branding struct {
	Name      string            `json:"name" doc:"The name in use, never empty"`
	ShortName string            `json:"shortName"`
	Color     string            `json:"color"`
	LoginText string            `json:"loginText"`
	Pages     map[string]string `json:"pages"`
	Logo      string            `json:"logo" doc:"sha256 of the logo; empty without one"`
	Own       string            `json:"ownName" doc:"The product's name, used when none is set"`
}

type storedLogo struct {
	SHA256 string `json:"sha256"`
	PNG    []byte `json:"png"`
}

var (
	hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	pageID   = regexp.MustCompile(`^[a-z][a-z-]{0,30}$`)
)

func (d *Deps) branding(ctx context.Context) (Branding, error) {
	var s BrandingSettings
	if _, err := GetSetting(ctx, d.DB, brandingKey, &s); err != nil {
		return Branding{}, err
	}
	var logo storedLogo
	if _, err := GetSetting(ctx, d.DB, logoKey, &logo); err != nil {
		return Branding{}, err
	}
	b := Branding{Name: s.Name, ShortName: s.ShortName, Color: s.Color, LoginText: s.LoginText, Pages: s.Pages, Logo: logo.SHA256, Own: d.Cfg.Branding.Name}
	if b.Name == "" {
		b.Name = b.Own
	}
	if b.Pages == nil {
		b.Pages = map[string]string{}
	}
	return b, nil
}

// bundleBranding is the part devices show; nothing without a name or logo of its own.
func bundleBranding(ctx context.Context, q entity.Querier) (*policy.Branding, error) {
	var s BrandingSettings
	if _, err := GetSetting(ctx, q, brandingKey, &s); err != nil {
		return nil, err
	}
	var logo struct {
		SHA256 string `json:"sha256"`
	}
	if _, err := GetSetting(ctx, q, logoKey, &logo); err != nil {
		return nil, err
	}
	if s.Name == "" && logo.SHA256 == "" {
		return nil, nil
	}
	return &policy.Branding{Name: s.Name, Logo: logo.SHA256}, nil
}

// Logo answers with the uploaded logo, or 404.
func (d *Deps) Logo(ctx context.Context) (*Image, error) {
	var l storedLogo
	ok, err := GetSetting(ctx, d.DB, logoKey, &l)
	if err != nil {
		return nil, err
	}
	if !ok || len(l.PNG) == 0 {
		return nil, huma.Error404NotFound("no logo")
	}
	return &Image{ContentType: "image/png", CacheControl: "no-cache", Body: l.PNG}, nil
}

// logoPNG fits an uploaded picture into a transparent square and re-encodes it,
// which also drops metadata.
func logoPNG(upload []byte) ([]byte, error) {
	src, err := decodePicture(upload)
	if err != nil {
		return nil, err
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	scale := float64(logoSide) / float64(max(w, h))
	fw, fh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	dst := image.NewNRGBA(image.Rect(0, 0, logoSide, logoSide))
	at := image.Rect((logoSide-fw)/2, (logoSide-fh)/2, (logoSide-fw)/2+fw, (logoSide-fh)/2+fh)
	draw.CatmullRom.Scale(dst, at, src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	err = png.Encode(&out, dst)
	return out.Bytes(), err
}

// WebManifest is what a browser reads to install the web app.
func (d *Deps) WebManifest(w http.ResponseWriter, r *http.Request) {
	b, err := d.branding(r.Context())
	if err != nil {
		http.Error(w, "branding", http.StatusInternalServerError)
		return
	}
	short := b.ShortName
	if short == "" {
		short = b.Name
	}
	icons := []map[string]string{
		{"src": "/icon.svg", "sizes": "any", "type": "image/svg+xml", "purpose": "any"},
		{"src": "/icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
		{"src": "/icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any"},
		{"src": "/icon-maskable.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
	}
	if b.Logo != "" {
		icons = []map[string]string{{"src": Prefix + "/branding/logo?v=" + b.Logo[:12], "sizes": "512x512", "type": "image/png", "purpose": "any"}}
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "/", "name": b.Name, "short_name": short, "theme_color": "#1a1b1e", "background_color": "#1a1b1e",
		"display": "standalone", "start_url": "/", "scope": "/", "icons": icons})
}

// AppIcon is the logo, or the product's own icon: for tabs and notifications,
// which only know one address.
func (d *Deps) AppIcon(w http.ResponseWriter, r *http.Request) {
	l, err := d.Logo(r.Context())
	if err != nil {
		own := "/icon.svg"
		if r.URL.Query().Has("png") { // iPhone and iPad take no SVG
			own = "/icon-512.png"
		}
		http.Redirect(w, r, own, http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", l.ContentType)
	w.Header().Set("Cache-Control", l.CacheControl)
	_, _ = w.Write(l.Body)
}

func (s *BrandingSettings) check() error {
	for _, f := range []*string{&s.Name, &s.ShortName, &s.Color, &s.LoginText} {
		*f = strings.TrimSpace(*f)
	}
	if s.Color != "" && !hexColor.MatchString(s.Color) {
		return fieldError("color", "color")
	}
	pages := map[string]string{}
	for id, name := range s.Pages {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if !pageID.MatchString(id) || len(s.Pages) > 40 {
			return fieldError("pages", "choose")
		}
		if len([]rune(name)) > 30 {
			return fieldError("pages."+id, "expected length <= 30")
		}
		pages[id] = name
	}
	s.Pages = pages
	return nil
}

func registerBranding(api huma.API, d *Deps) {
	tags := []string{"Settings"}
	type out struct{ Body Branding }
	may := func(ctx context.Context) (*auth.Principal, error) {
		p, err := signedIn(ctx)
		if err != nil {
			return nil, err
		}
		return p, crud.Err(auth.Require(p, "settings.server"))
	}
	now := func(ctx context.Context) (*out, error) {
		b, err := d.branding(ctx)
		return &out{b}, err
	}
	huma.Register(api, huma.Operation{OperationID: "get-branding", Method: http.MethodGet, Path: Prefix + "/branding", Tags: tags, Summary: "The name, colour and texts of this server (no sign-in needed)"},
		func(ctx context.Context, _ *struct{}) (*out, error) { return now(ctx) })
	huma.Register(api, huma.Operation{OperationID: "get-branding-logo", Method: http.MethodGet, Path: Prefix + "/branding/logo", Tags: tags, Summary: "The logo of this server (512 x 512 PNG, no sign-in needed)", Responses: imageResponse("image/png")},
		func(ctx context.Context, _ *struct{}) (*Image, error) { return d.Logo(ctx) })
	huma.Register(api, huma.Operation{OperationID: "update-branding", Method: http.MethodPut, Path: Prefix + "/branding", Tags: tags, Summary: "Change the name, colour and texts; empty goes back to the product's own"},
		func(ctx context.Context, in *struct{ Body BrandingSettings }) (*out, error) {
			p, err := may(ctx)
			if err != nil {
				return nil, err
			}
			if err := in.Body.check(); err != nil {
				return nil, err
			}
			if err := PutSetting(ctx, d.DB, brandingKey, p.UserID, in.Body, d.Now()); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.branding", "settings/branding", in.Body)
			d.Changed(ctx, "settings", "branding")
			return now(ctx)
		})
	huma.Register(api, huma.Operation{OperationID: "set-branding-logo", Method: http.MethodPut, Path: Prefix + "/branding/logo", Tags: tags, Summary: "Set the logo (PNG, JPEG, GIF or WebP; fitted into a transparent square)", MaxBodyBytes: 8 << 20},
		func(ctx context.Context, in *struct {
			RawBody []byte `contentType:"application/octet-stream"`
		}) (*out, error) {
			p, err := may(ctx)
			if err != nil {
				return nil, err
			}
			b, err := logoPNG(in.RawBody)
			if err != nil {
				return nil, err
			}
			sum := sha256.Sum256(b)
			if err := PutSetting(ctx, d.DB, logoKey, p.UserID, storedLogo{hex.EncodeToString(sum[:]), b}, d.Now()); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.branding_logo", "settings/branding", nil)
			d.Changed(ctx, "settings", "branding")
			return now(ctx)
		})
	huma.Register(api, huma.Operation{OperationID: "delete-branding-logo", Method: http.MethodDelete, Path: Prefix + "/branding/logo", Tags: tags, Summary: "Go back to the product's own icon"},
		func(ctx context.Context, _ *struct{}) (*out, error) {
			p, err := may(ctx)
			if err != nil {
				return nil, err
			}
			if err := PutSetting(ctx, d.DB, logoKey, p.UserID, storedLogo{}, d.Now()); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.branding_logo_removed", "settings/branding", nil)
			d.Changed(ctx, "settings", "branding")
			return now(ctx)
		})
}
