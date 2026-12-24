package v1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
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

const brandingKey = "branding"

// The backgrounds a server can choose from; the pictures of the first two come with the apps (shared/brand).
const (
	backgroundHill    = "hill"
	backgroundPicture = "picture"
)

// A brandPicture is a picture a server can put in place of the product's own.
type brandPicture struct {
	kind, key, contentType, about string
	convert                       func([]byte) ([]byte, error)
}

var (
	brandLogo       = brandPicture{"logo", "branding.logo", "image/png", "logo of this server (512 x 512 PNG", logoPNG}
	brandWordmark   = brandPicture{"wordmark", "branding.wordmark", "image/png", "written name of this server, shown in place of the name (PNG, at most 1200 x 300", wordmarkPNG}
	brandBackground = brandPicture{"background", "branding.background", "image/jpeg", "background picture of this server (JPEG, at most 2560 x 1600", backgroundJPEG}
	brandPictures   = []brandPicture{brandLogo, brandWordmark, brandBackground}
)

// BrandingSettings are what a household or organization puts in place of the
// product's own name and looks (Settings > Branding). Empty is the product's own.
type BrandingSettings struct {
	Name      string `json:"name" maxLength:"60"`
	ShortName string `json:"shortName" maxLength:"20" doc:"Under the icon of the installed web app"`
	Color     string `json:"color" maxLength:"7" doc:"#rrggbb: buttons and links, in every theme"`
	LoginText string `json:"loginText" maxLength:"500" doc:"Shown on the sign-in page, to anybody who opens it"`
	// Which one, not where: every page with a background has the same.
	Background string `json:"background,omitempty" enum:"hill,blocks,plain,picture" doc:"The background of the sign-in page and the devices' pages; picture is the uploaded one"`
}

// Branding is what everybody sees, signed in or not.
type Branding struct {
	Name       string `json:"name" doc:"The name in use, never empty"`
	ShortName  string `json:"shortName"`
	Color      string `json:"color"`
	LoginText  string `json:"loginText"`
	Logo       string `json:"logo" doc:"sha256 of the logo; empty without one"`
	Wordmark   string `json:"wordmark" doc:"sha256 of the wordmark; empty without one"`
	Background string `json:"background" enum:"hill,blocks,plain,picture"`
	Picture    string `json:"picture" doc:"sha256 of the background picture; empty without one"`
	Own        string `json:"ownName" doc:"The product's name, used when none is set"`
}

type storedPicture struct {
	SHA256 string `json:"sha256"`
	Data   []byte `json:"png"`
}

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (d *Deps) branding(ctx context.Context) (Branding, error) {
	s, hash, err := brandSettings(ctx, d.DB)
	if err != nil {
		return Branding{}, err
	}
	b := Branding{Name: s.Name, ShortName: s.ShortName, Color: s.Color, LoginText: s.LoginText, Background: s.Background, Own: d.Cfg.Branding.Name,
		Logo: hash[brandLogo.kind], Wordmark: hash[brandWordmark.kind], Picture: hash[brandBackground.kind]}
	if b.Name == "" {
		b.Name = b.Own
	}
	return b, nil
}

// brandSettings are the settings with the hash of every picture there is.
func brandSettings(ctx context.Context, q entity.Querier) (BrandingSettings, map[string]string, error) {
	var s BrandingSettings
	if _, err := GetSetting(ctx, q, brandingKey, &s); err != nil {
		return s, nil, err
	}
	hash := map[string]string{}
	for _, p := range brandPictures {
		var x struct {
			SHA256 string `json:"sha256"`
		}
		if _, err := GetSetting(ctx, q, p.key, &x); err != nil {
			return s, nil, err
		}
		hash[p.kind] = x.SHA256
	}
	if s.Background == "" || s.Background == backgroundPicture && hash[brandBackground.kind] == "" {
		s.Background = backgroundHill
	}
	return s, hash, nil
}

// bundleBranding is the part devices show; nothing when all of it is the product's own.
func bundleBranding(ctx context.Context, q entity.Querier) (*policy.Branding, error) {
	s, hash, err := brandSettings(ctx, q)
	if err != nil {
		return nil, err
	}
	b := policy.Branding{Name: s.Name, Logo: hash[brandLogo.kind], Wordmark: hash[brandWordmark.kind], Color: s.Color}
	if s.Background != backgroundHill {
		b.Background = s.Background
	}
	if s.Background == backgroundPicture {
		b.Picture = hash[brandBackground.kind]
	}
	if b == (policy.Branding{}) {
		return nil, nil
	}
	return &b, nil
}

// BrandPicture answers with an uploaded picture of the branding, or 404.
func (d *Deps) BrandPicture(ctx context.Context, kind string) (*Image, error) {
	for _, p := range brandPictures {
		if p.kind != kind {
			continue
		}
		var x storedPicture
		ok, err := GetSetting(ctx, d.DB, p.key, &x)
		if err != nil {
			return nil, err
		}
		if ok && len(x.Data) > 0 {
			return &Image{ContentType: p.contentType, CacheControl: "no-cache", Body: x.Data}, nil
		}
	}
	return nil, huma.Error404NotFound("no " + kind)
}

// Uploaded pictures are always encoded again, which also drops metadata.

// logoPNG fits a picture into a transparent square.
func logoPNG(upload []byte) ([]byte, error) {
	const side = 512
	src, err := decodePicture(upload)
	if err != nil {
		return nil, err
	}
	w, h := fitted(src, side, side, true)
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	at := image.Rect((side-w)/2, (side-h)/2, (side-w)/2+w, (side-h)/2+h)
	draw.CatmullRom.Scale(dst, at, src, src.Bounds(), draw.Src, nil)
	return encodePNG(dst)
}

// wordmarkPNG keeps the shape and the transparent parts.
func wordmarkPNG(upload []byte) ([]byte, error) {
	src, err := decodePicture(upload)
	if err != nil {
		return nil, err
	}
	w, h := fitted(src, 1200, 300, false)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return encodePNG(dst)
}

func backgroundJPEG(upload []byte) ([]byte, error) {
	src, err := decodePicture(upload)
	if err != nil {
		return nil, err
	}
	w, h := fitted(src, 2560, 1600, false)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 82})
	return out.Bytes(), err
}

func encodePNG(m image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := png.Encode(&out, m)
	return out.Bytes(), err
}

// fitted is the size of a picture inside w x h; only [grow] makes it larger than it is.
func fitted(m image.Image, w, h int, grow bool) (int, int) {
	mw, mh := m.Bounds().Dx(), m.Bounds().Dy()
	scale := min(float64(w)/float64(mw), float64(h)/float64(mh))
	if !grow {
		scale = min(scale, 1)
	}
	return max(1, int(float64(mw)*scale)), max(1, int(float64(mh)*scale))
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
	// What the installed app shows while it starts.
	ground := "#073F3B"
	if b.Color != "" || b.Logo != "" {
		ground = "#1a1b1e"
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "/", "name": b.Name, "short_name": short, "theme_color": ground, "background_color": ground,
		"display": "standalone", "start_url": "/", "scope": "/", "icons": icons})
}

// AppIcon is the logo, or the product's own icon: for tabs and notifications,
// which only know one address.
func (d *Deps) AppIcon(w http.ResponseWriter, r *http.Request) {
	l, err := d.BrandPicture(r.Context(), brandLogo.kind)
	if err != nil {
		own := "/icon.svg"
		switch q := r.URL.Query(); {
		case q.Has("png"): // iPhone and iPad take no SVG
			own = "/apple-touch-icon.png"
		case q.Has("tab"): // drawn for 16 to 32 pixels
			own = "/icon-small.svg"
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
	// store keeps a picture, or takes it away without one. The background picture is also the background in use.
	store := func(ctx context.Context, p brandPicture, data []byte) (*out, error) {
		who, err := may(ctx)
		if err != nil {
			return nil, err
		}
		x, audit := storedPicture{}, "settings.branding_"+p.kind
		if data == nil {
			audit += "_removed"
		} else {
			if x.Data, err = p.convert(data); err != nil {
				return nil, err
			}
			sum := sha256.Sum256(x.Data)
			x.SHA256 = hex.EncodeToString(sum[:])
		}
		if err := PutSetting(ctx, d.DB, p.key, who.UserID, x, d.Now()); err != nil {
			return nil, err
		}
		if p.kind == brandBackground.kind {
			var s BrandingSettings
			if _, err := GetSetting(ctx, d.DB, brandingKey, &s); err != nil {
				return nil, err
			}
			if data != nil {
				s.Background = backgroundPicture
			} else if s.Background == backgroundPicture {
				s.Background = ""
			}
			if err := PutSetting(ctx, d.DB, brandingKey, who.UserID, s, d.Now()); err != nil {
				return nil, err
			}
		}
		d.Audit(ctx, audit, "settings/branding", nil)
		d.Changed(ctx, "settings", "branding")
		return now(ctx)
	}
	for _, p := range brandPictures {
		at := Prefix + "/branding/" + p.kind
		huma.Register(api, huma.Operation{OperationID: "get-branding-" + p.kind, Method: http.MethodGet, Path: at, Tags: tags, Summary: "The " + p.about + ", no sign-in needed)", Responses: imageResponse(p.contentType)},
			func(ctx context.Context, _ *struct{}) (*Image, error) { return d.BrandPicture(ctx, p.kind) })
		huma.Register(api, huma.Operation{OperationID: "set-branding-" + p.kind, Method: http.MethodPut, Path: at, Tags: tags, Summary: "Set the " + p.kind + " (PNG, JPEG, GIF or WebP)", MaxBodyBytes: 8 << 20},
			func(ctx context.Context, in *struct {
				RawBody []byte `contentType:"application/octet-stream"`
			}) (*out, error) {
				if in.RawBody == nil {
					in.RawBody = []byte{}
				}
				return store(ctx, p, in.RawBody)
			})
		huma.Register(api, huma.Operation{OperationID: "delete-branding-" + p.kind, Method: http.MethodDelete, Path: at, Tags: tags, Summary: "Go back to the product's own " + p.kind},
			func(ctx context.Context, _ *struct{}) (*out, error) { return store(ctx, p, nil) })
	}
}
