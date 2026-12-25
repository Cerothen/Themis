package v1

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/games"
)

// GameErr maps custom game errors to HTTP answers.
func GameErr(err error) error {
	var inv *games.InvalidError
	switch {
	case errors.As(err, &inv):
		return huma.Error422UnprocessableEntity(inv.Msg)
	case errors.Is(err, games.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, games.ErrReferenced), errors.Is(err, games.ErrLast), errors.Is(err, games.ErrConflict), errors.Is(err, games.ErrBuiltin):
		return huma.Error409Conflict(err.Error())
	}
	return err
}

// GameVersionPath names one version of an uploaded game.
type GameVersionPath struct {
	ID      string `path:"id" maxLength:"64"`
	Version string `path:"version" maxLength:"32"`
}

// ReplayLink is a short-lived address to play or replay a game version.
type ReplayLink struct {
	URL       string    `json:"url" doc:"Load it in an iframe with sandbox=\"allow-scripts\" only"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// GamePath names a game.
type GamePath struct {
	ID string `path:"id" maxLength:"64"`
}

// GamePreview answers with the picture of a game, or 404.
func (d *Deps) GamePreview(ctx context.Context, id string) (*Image, error) {
	b, err := d.Games.Preview(ctx, id)
	if err != nil {
		return nil, GameErr(err)
	}
	return &Image{ContentType: "image/jpeg", CacheControl: "private, max-age=3600", Body: b}, nil
}

func registerCustomGames(api huma.API, d *Deps) {
	tags := []string{"Custom games"}
	view := func(ctx context.Context) error {
		p := auth.FromContext(ctx)
		if p == nil || (!p.Can("policies.view") && !p.Can("learning.edit") && !p.Can("reports.view")) {
			return crud.Err(auth.ErrForbidden)
		}
		return nil
	}
	huma.Register(api, huma.Operation{OperationID: "list-custom-games", Method: http.MethodGet, Path: Prefix + "/custom-games", Tags: tags, Summary: "All games made as packages, with their versions"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []games.Game }, error) {
			if err := view(ctx); err != nil {
				return nil, err
			}
			l, err := d.Games.List(ctx)
			return &struct{ Body []games.Game }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "upload-custom-game", Method: http.MethodPost, Path: Prefix + "/custom-games", Tags: tags,
		Summary: "Upload a game package: .zip, .tar, .tar.gz, .tar.zst, .tar.xz or .tar.bz2. It then appears in the list of games", DefaultStatus: http.StatusCreated, MaxBodyBytes: games.MaxPackage, Metadata: holding("learning.edit")},
		func(ctx context.Context, in *struct {
			RawBody []byte `contentType:"application/octet-stream"`
		}) (*struct{ Body games.Version }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			v, err := d.Games.Add(ctx, in.RawBody, p.UserID)
			if err != nil {
				return nil, GameErr(err)
			}
			d.Audit(ctx, "custom_game.uploaded", "custom-game/"+v.GameID, map[string]string{"version": v.Version})
			return &struct{ Body games.Version }{*v}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "allow-custom-game-permissions", Method: http.MethodPut, Path: Prefix + "/custom-games/{id}/permissions", Tags: tags,
		Summary: "Decide what a game may do beyond a browser page", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID   string `path:"id" maxLength:"64"`
			Body struct {
				Allowed map[string]bool `json:"allowed" doc:"By permission name, or internet:<host>. Ones left out stay as they are"`
			}
		}) (*struct{}, error) {
			if err := auth.Require(auth.FromContext(ctx), "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.Games.Allow(ctx, in.ID, in.Body.Allowed); err != nil {
				return nil, GameErr(err)
			}
			d.Audit(ctx, "custom_game.permissions", "custom-game/"+in.ID, in.Body.Allowed)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "get-custom-game-preview", Method: http.MethodGet, Path: Prefix + "/custom-games/{id}/preview", Tags: tags,
		Summary: "The picture of a game (480 x 360 JPEG)", Responses: imageResponse("image/jpeg")},
		func(ctx context.Context, in *GamePath) (*Image, error) {
			if err := view(ctx); err != nil {
				return nil, err
			}
			return d.GamePreview(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-custom-game-preview", Method: http.MethodPut, Path: Prefix + "/custom-games/{id}/preview", Tags: tags,
		Summary: "Set the picture of a game (PNG, JPEG or WebP; the middle 4 by 3 is kept). It comes before the one in the package", DefaultStatus: http.StatusNoContent, MaxBodyBytes: games.MaxPreview},
		func(ctx context.Context, in *struct {
			GamePath
			RawBody []byte `contentType:"application/octet-stream"`
		}) (*struct{}, error) {
			if err := auth.Require(auth.FromContext(ctx), "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.Games.SetPreview(ctx, in.ID, in.RawBody); err != nil {
				return nil, GameErr(err)
			}
			d.Audit(ctx, "custom_game.preview_set", "custom-game/"+in.ID, nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-custom-game-preview", Method: http.MethodDelete, Path: Prefix + "/custom-games/{id}/preview", Tags: tags,
		Summary: "Go back to the picture in the package", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *GamePath) (*struct{}, error) {
			if err := auth.Require(auth.FromContext(ctx), "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.Games.ResetPreview(ctx, in.ID); err != nil {
				return nil, GameErr(err)
			}
			d.Audit(ctx, "custom_game.preview_removed", "custom-game/"+in.ID, nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "activate-custom-game-version", Method: http.MethodPut, Path: Prefix + "/custom-games/{id}/active", Tags: tags,
		Summary: "Choose the version devices get"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id" maxLength:"64"`
			Body struct {
				Version string `json:"version" minLength:"1" maxLength:"32"`
			}
		}) (*struct{ Body games.Version }, error) {
			if err := auth.Require(auth.FromContext(ctx), "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			v, err := d.Games.Activate(ctx, in.ID, in.Body.Version)
			if err != nil {
				return nil, GameErr(err)
			}
			d.Audit(ctx, "custom_game.activated", "custom-game/"+in.ID, map[string]string{"version": v.Version})
			return &struct{ Body games.Version }{*v}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "download-custom-game-version", Method: http.MethodGet, Path: Prefix + "/custom-games/{id}/versions/{version}/package", Tags: tags,
		Summary:   "A version as a .zip, to change it and upload it again",
		Responses: map[string]*huma.Response{"200": {Description: "The package", Content: map[string]*huma.MediaType{"application/zip": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}}}},
		func(ctx context.Context, in *GameVersionPath) (*struct {
			ContentType string `header:"Content-Type"`
			Disposition string `header:"Content-Disposition"`
			Body        []byte
		}, error) {
			if err := view(ctx); err != nil {
				return nil, err
			}
			name, b, err := d.Games.Export(ctx, in.ID, in.Version)
			if err != nil {
				return nil, GameErr(err)
			}
			return &struct {
				ContentType string `header:"Content-Type"`
				Disposition string `header:"Content-Disposition"`
				Body        []byte
			}{"application/zip", `attachment; filename="` + name + `"`, b}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-custom-game-version", Method: http.MethodDelete, Path: Prefix + "/custom-games/{id}/versions/{version}", Tags: tags,
		Summary: "Delete a version other than the one the installed server brings. Its rounds stay in the reports and are replayed with the active version", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			GameVersionPath
			Played bool `query:"played" doc:"Delete it even though rounds were played with it; without this the answer is then 409"`
		}) (*struct{}, error) {
			if err := auth.Require(auth.FromContext(ctx), "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.Games.Delete(ctx, in.ID, in.Version, in.Played); err != nil {
				return nil, GameErr(err)
			}
			d.Audit(ctx, "custom_game.deleted", "custom-game/"+in.ID, map[string]string{"version": in.Version})
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "custom-game-replay-url", Method: http.MethodPost, Path: Prefix + "/custom-games/{id}/versions/{version}/replay-url", Tags: tags, Summary: "Signed link to play or replay a version in the browser"},
		func(ctx context.Context, in *GameVersionPath) (*struct{ Body ReplayLink }, error) {
			if err := view(ctx); err != nil {
				return nil, err
			}
			if _, err := d.Games.Version(ctx, in.ID, in.Version); err != nil {
				return nil, GameErr(err)
			}
			u, exp := d.Games.ReplayURL(in.ID, in.Version, d.Now())
			return &struct{ Body ReplayLink }{ReplayLink{u, exp}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "list-custom-game-sessions", Method: http.MethodGet, Path: Prefix + "/custom-games/sessions", Tags: tags, Summary: "Played rounds with their replay data, newest first"},
		func(ctx context.Context, in *struct {
			Child string `query:"childId"`
			Game  string `query:"gameId"`
			Limit int    `query:"limit" minimum:"1" maximum:"500" default:"100"`
		}) (*struct{ Body []games.Session }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "reports.view"); err != nil {
				return nil, crud.Err(err)
			}
			l, err := d.Games.Sessions(ctx, in.Child, in.Game, "", "", "", in.Limit)
			if err != nil {
				return nil, err
			}
			out := []games.Session{}
			for _, x := range l {
				if p.CanChild("reports.view", x.ChildID) {
					out = append(out, x)
				}
			}
			return &struct{ Body []games.Session }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "reset-custom-game-state", Method: http.MethodDelete, Path: Prefix + "/children/{child}/custom-games/{id}/state", Tags: tags, Summary: "Forget a child's saved progress in a game", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			Child string `path:"child"`
			ID    string `path:"id"`
		}) (*struct{}, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "learning.edit"); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.canSeeChild(p, in.Child); err != nil {
				return nil, crud.Err(err)
			}
			return nil, d.Games.ResetState(ctx, in.Child, in.ID)
		})
}
