package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/games"
)

func gamesErr(err error) error {
	var inv *games.InvalidError
	switch {
	case errors.As(err, &inv):
		return huma.Error422UnprocessableEntity(inv.Msg)
	case errors.Is(err, games.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, games.ErrReferenced), errors.Is(err, games.ErrConflict):
		return huma.Error409Conflict(err.Error())
	}
	return err
}

type gameVersionPath struct {
	ID      string `path:"id" maxLength:"64"`
	Version string `path:"version" maxLength:"32"`
}

type replayLink struct {
	URL       string    `json:"url" doc:"Signed path to index.html; load it in an iframe with sandbox=\"allow-scripts\" only"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Server) registerCustomGames(a huma.API) {
	tags := []string{"Custom games"}
	g := s.d.Games

	huma.Register(a, secured(huma.Operation{OperationID: "list-custom-games", Method: http.MethodGet, Path: "/api/v1/custom-games",
		Summary: "Uploaded custom game packages and their versions", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct {
			Body struct {
				Items []games.Game `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			list, err := g.List(ctx)
			out := &struct {
				Body struct {
					Items []games.Game `json:"items"`
				}
			}{}
			out.Body.Items = list
			return out, err
		})

	huma.Register(a, secured(huma.Operation{OperationID: "upload-custom-game", Method: http.MethodPost, Path: "/api/v1/custom-games",
		Summary: "Upload a custom game package (.tar)", Description: "Raw .tar body (or a .zip holding one .tar; the hash is the .tar's) with manifest.json and index.html at the top or in one folder. " +
			"Spec 1.x and 2.0 manifests are read; 2.0 packages must also refer to their files with relative, exact-case paths. " +
			"Uploading the same id and version again with other bytes is refused (409): raise the version.",
		Tags: tags, DefaultStatus: http.StatusCreated, MaxBodyBytes: games.MaxPackage}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			RawBody []byte `contentType:"application/x-tar"`
		}) (*struct{ Body games.Version }, error) {
			p, err := requireRole(ctx, auth.RoleAdmin)
			if err != nil {
				return nil, err
			}
			v, err := g.Add(ctx, in.RawBody, p.GuardianID)
			if err != nil {
				return nil, gamesErr(err)
			}
			s.audit(ctx, "custom_game.upload", v.GameID+" "+v.Version)
			return &struct{ Body games.Version }{Body: *v}, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "delete-custom-game-version", Method: http.MethodDelete, Path: "/api/v1/custom-games/{id}/versions/{version}",
		Summary: "Delete a version no session refers to", Description: "409 while any session refers to it, so old sessions can always be replayed.",
		Tags: tags, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *gameVersionPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := g.Delete(ctx, in.ID, in.Version); err != nil {
				return nil, gamesErr(err)
			}
			s.audit(ctx, "custom_game.delete", in.ID+" "+in.Version)
			return nil, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "custom-game-replay-url", Method: http.MethodPost, Path: "/api/v1/custom-games/{id}/versions/{version}/replay-url",
		Summary: "Short-lived signed link to play or replay a version in the console", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *gameVersionPath) (*struct{ Body replayLink }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if _, err := g.Version(ctx, in.ID, in.Version); err != nil {
				return nil, gamesErr(err)
			}
			u, exp := g.ReplayURL(in.ID, in.Version, time.Now())
			return &struct{ Body replayLink }{Body: replayLink{u, exp}}, nil
		})

	type childGamesBody struct {
		Items []games.ChildGame `json:"items" maxItems:"200"`
	}
	huma.Register(a, secured(huma.Operation{OperationID: "get-child-custom-games", Method: http.MethodGet, Path: "/api/v1/children/{id}/custom-games",
		Summary: "A child's settings for each custom game", Description: "Games without saved settings are off (weight 0).", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*struct{ Body childGamesBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			list, err := g.ChildGames(ctx, in.ID)
			return &struct{ Body childGamesBody }{Body: childGamesBody{list}}, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-child-custom-games", Method: http.MethodPut, Path: "/api/v1/children/{id}/custom-games",
		Summary: "Set a child's settings for the custom games listed", Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body childGamesBody
		}) (*struct{ Body childGamesBody }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			if err := g.SetChildGames(ctx, in.ID, in.Body.Items); err != nil {
				return nil, gamesErr(err)
			}
			list, err := g.ChildGames(ctx, in.ID)
			return &struct{ Body childGamesBody }{Body: childGamesBody{list}}, err
		})

	type sessionsBody struct {
		Items []games.Session `json:"items"`
	}
	huma.Register(a, secured(huma.Operation{OperationID: "list-custom-game-sessions", Method: http.MethodGet, Path: "/api/v1/custom-games/sessions",
		Summary: "Played custom game puzzles with their replay data, newest first", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child string `query:"child"`
			Game  string `query:"game"`
			Limit int    `query:"limit" minimum:"1" maximum:"500" default:"100"`
		}) (*struct{ Body sessionsBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			sc, err := s.scope(ctx)
			if err != nil {
				return nil, err
			}
			if in.Child != "" && !sc.Has(in.Child) {
				return nil, huma.Error404NotFound("not found")
			}
			list, err := g.Sessions(ctx, in.Child, in.Game, in.Limit)
			if err != nil {
				return nil, err
			}
			out := list[:0]
			for _, x := range list {
				if sc.All || sc.Has(x.ChildID) {
					out = append(out, x)
				}
			}
			return &struct{ Body sessionsBody }{Body: sessionsBody{out}}, nil
		})

	// Device side
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-download-custom-game", Method: http.MethodGet, Path: "/api/device/v1/custom-games/{id}/versions/{version}/package",
		Summary:   "Download a custom game package; check its SHA-256 against package_hash before unpacking",
		Responses: map[string]*huma.Response{"200": {Description: "The .tar", Content: map[string]*huma.MediaType{"application/x-tar": {}}}},
	}), func(ctx context.Context, in *gameVersionPath) (*huma.StreamResponse, error) {
		if _, err := requireDevice(ctx); err != nil {
			return nil, err
		}
		v, err := g.Version(ctx, in.ID, in.Version)
		if err != nil {
			return nil, gamesErr(err)
		}
		f, err := os.Open(g.Path(v.PackageHash))
		if err != nil {
			return nil, huma.Error404NotFound("package file missing")
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			defer f.Close()
			hc.SetHeader("Content-Type", "application/x-tar")
			hc.SetHeader("Content-Length", strconv.FormatInt(v.Size, 10))
			hc.SetHeader("X-Package-Hash", v.PackageHash)
			io.Copy(hc.BodyWriter(), f)
		}}, nil
	})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-upload-custom-game-sessions", Method: http.MethodPost, Path: "/api/device/v1/custom-games/sessions",
		Summary: "Upload played custom game puzzles", Description: "Idempotent by session id. Sessions for an unknown version or another package hash are dropped."}),
		func(ctx context.Context, in *struct {
			Body struct {
				Items []games.Session `json:"items" maxItems:"500"`
			}
		}) (*struct {
			Body struct {
				Stored int `json:"stored"`
			}
		}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			n, err := g.Record(ctx, id, in.Body.Items)
			out := &struct {
				Body struct {
					Stored int `json:"stored"`
				}
			}{}
			out.Body.Stored = n
			return out, err
		})

	type stateQuery struct {
		ID    string `path:"id" maxLength:"64"`
		Child string `query:"child" required:"true" maxLength:"64"`
	}
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-get-custom-game-state", Method: http.MethodGet, Path: "/api/device/v1/custom-games/{id}/state",
		Summary: "A child's saved state for a game", Description: "Spec 2.0 saveState, shared by the child's devices; 404 when there is none."}),
		func(ctx context.Context, in *stateQuery) (*struct{ Body games.SavedState }, error) {
			if _, err := requireDevice(ctx); err != nil {
				return nil, err
			}
			st, err := g.State(ctx, in.Child, in.ID)
			if err != nil {
				return nil, gamesErr(err)
			}
			return &struct{ Body games.SavedState }{*st}, nil
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-put-custom-game-state", Method: http.MethodPut, Path: "/api/device/v1/custom-games/{id}/state",
		Summary: "Save a child's state for a game", Description: "Kept unless a newer save (by updatedAt) is already stored.", DefaultStatus: http.StatusNoContent}),
		func(ctx context.Context, in *struct {
			ID    string `path:"id" maxLength:"64"`
			Child string `query:"child" required:"true" maxLength:"64"`
			Body  games.SavedState
		}) (*struct{}, error) {
			dev, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			return nil, gamesErr(g.SetState(ctx, dev, in.Child, in.ID, in.Body))
		})
	huma.Register(a, secured(huma.Operation{OperationID: "reset-child-custom-game-state", Method: http.MethodDelete, Path: "/api/v1/children/{child}/custom-games/{id}/state",
		Summary: "Forget a child's saved progress in a game", Tags: tags, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			Child string `path:"child" maxLength:"64"`
			ID    string `path:"id" maxLength:"64"`
		}) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.Child); err != nil {
				return nil, err
			}
			return nil, g.ResetState(ctx, in.Child, in.ID)
		})
}