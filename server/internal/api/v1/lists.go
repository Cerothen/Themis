package v1

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/domainlist"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/guard"
)

type listSource struct {
	ID, URL, Format, Hash string
	Hours                 int
	Last                  *string
	Failed                bool
}

// ListRefresh is the outcome of fetching a group's source list.
type ListRefresh struct {
	Domains int    `json:"domains"`
	Error   string `json:"error,omitempty"`
}

func (d *Deps) listSources(ctx context.Context) ([]listSource, error) {
	return query(ctx, d, func(v *listSource) []any {
		return []any{&v.ID, &v.URL, &v.Format, &v.Hash, &v.Hours, &v.Last, &v.Failed}
	},
		`SELECT id, source_url, source_format, source_hash, refresh_hours, last_refreshed_at, last_error <> '' FROM domain_group WHERE source_url <> ''`)
}

// refreshList fetches one source and stores it. A failed fetch keeps the old
// list and records why.
func (d *Deps) refreshList(ctx context.Context, s listSource) (ListRefresh, error) {
	var out ListRefresh
	hash, err := func() (string, error) {
		client := guard.NewClient(guard.Options{AllowPrivate: d.Cfg.Security.AllowPrivateFetch, Timeout: 2 * time.Minute})
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
		if err != nil {
			return "", err
		}
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return "", errString("the source answered " + res.Status)
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, domainlist.MaxBytes+1))
		if err != nil {
			return "", err
		}
		if len(body) > domainlist.MaxBytes {
			return "", errString("the list is larger than 40 MB")
		}
		domains, err := domainlist.Parse(body, s.Format)
		if err != nil {
			return "", err
		}
		out.Domains = len(domains)
		return domainlist.Save(d.Cfg.DataDir, domains)
	}()
	if err != nil {
		out.Error, hash = err.Error(), s.Hash
	}
	if _, err := d.DB.ExecContext(ctx, `UPDATE domain_group SET source_hash = ?, last_error = ?, last_refreshed_at = ? WHERE id = ?`,
		hash, out.Error, entity.Timestamp(d.Now()), s.ID); err != nil {
		return out, err
	}
	if hash != s.Hash {
		d.Changed(ctx, "domain-group", s.ID)
	}
	return out, nil
}

type errString string

func (e errString) Error() string { return string(e) }

// RefreshLists fetches every source list that is due and drops unused files.
func (d *Deps) RefreshLists(ctx context.Context) error {
	sources, err := d.listSources(ctx)
	if err != nil {
		return err
	}
	for _, s := range sources {
		// A failed fetch is tried again on the next hourly round.
		if s.Last != nil && !s.Failed {
			if t, err := time.Parse(time.RFC3339Nano, *s.Last); err == nil && d.Now().Sub(t) < time.Duration(s.Hours)*time.Hour-5*time.Minute {
				continue
			}
		}
		r, err := d.refreshList(ctx, s)
		if err != nil {
			return err
		}
		if r.Error != "" {
			slog.Warn("refreshing a domain list", "group", s.ID, "err", r.Error)
		}
	}
	if sources, err = d.listSources(ctx); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, s := range sources {
		keep[s.Hash] = true
	}
	domainlist.Prune(d.Cfg.DataDir, keep)
	return nil
}

func registerLists(api huma.API, d *Deps) {
	huma.Register(api, huma.Operation{OperationID: "refresh-domain-group", Method: http.MethodPost, Path: Prefix + "/domain-groups/{id}/refresh", Tags: []string{"Policy groups"}, Summary: "Fetch a group's source list now"},
		func(ctx context.Context, in *idPath) (*struct{ Body ListRefresh }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "primitives.edit"); err != nil {
				return nil, crud.Err(err)
			}
			sources, err := d.listSources(ctx)
			if err != nil {
				return nil, err
			}
			for _, s := range sources {
				if s.ID == in.ID {
					r, err := d.refreshList(ctx, s)
					return &struct{ Body ListRefresh }{r}, err
				}
			}
			return nil, huma.Error404NotFound("this group has no source list")
		})
}
