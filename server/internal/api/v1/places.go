package v1

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/guard"
)

// LocationPoint is one recorded position.
type LocationPoint struct {
	Lat       float64  `json:"lat"`
	Lon       float64  `json:"lon"`
	AccuracyM *float64 `json:"accuracyM,omitempty"`
	At        string   `json:"at"`
}

// PlaceVisit is an arrival at or departure from a place.
type PlaceVisit struct {
	Place string `json:"place"`
	Kind  string `json:"kind" enum:"arrive,leave"`
	At    string `json:"at"`
}

// LocationHistory is where a device was in a range.
type LocationHistory struct {
	Points []LocationPoint `json:"points" doc:"Oldest first, newest 5000"`
	Events []PlaceVisit    `json:"events"`
}

// MapConfig tells the web UI where map pictures come from.
type MapConfig struct {
	TileURL       string `json:"tileUrl"`
	SearchEnabled bool   `json:"searchEnabled"`
}

// GeoResult is one address match.
type GeoResult struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// geocoder asks the search service at most once a second and remembers answers.
type geocoder struct {
	mu    sync.Mutex
	last  time.Time
	cache map[string][]GeoResult
}

func (g *geocoder) search(ctx context.Context, d *Deps, q string) ([]GeoResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r, ok := g.cache[q]; ok {
		return r, nil
	}
	if wait := time.Second - time.Since(g.last); wait > 0 {
		time.Sleep(wait)
	}
	g.last = time.Now()
	u, err := url.Parse(d.Cfg.Maps.SearchURL)
	if err != nil {
		return nil, err
	}
	v := u.Query()
	v.Set("q", q)
	v.Set("format", "jsonv2")
	v.Set("limit", "5")
	u.RawQuery = v.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "self-hosted-family-server") // deliberately generic
	res, err := guard.NewClient(guard.Options{AllowPrivate: d.Cfg.Security.AllowPrivateFetch, Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errString("the search service answered " + res.Status)
	}
	var raw []struct {
		Name string `json:"display_name"`
		Lat  string `json:"lat"`
		Lon  string `json:"lon"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&raw); err != nil {
		return nil, err
	}
	out := []GeoResult{}
	for _, r := range raw {
		lat, err1 := strconv.ParseFloat(r.Lat, 64)
		lon, err2 := strconv.ParseFloat(r.Lon, 64)
		if err1 == nil && err2 == nil {
			out = append(out, GeoResult{Name: r.Name, Lat: lat, Lon: lon})
		}
	}
	if g.cache == nil || len(g.cache) > 500 {
		g.cache = map[string][]GeoResult{}
	}
	g.cache[q] = out
	return out, nil
}

// mayReportDevice allows the history of a device to those who may see the reports of a child
// who uses it.
func (d *Deps) mayReportDevice(ctx context.Context, p *auth.Principal, id string) error {
	if err := auth.Require(p, "reports.view"); err != nil {
		return err
	}
	if p.AllChildren() {
		return d.canSeeDevice(ctx, p, id)
	}
	w, args := theirs(p, "child_id", p.ChildrenWith("reports.view"))
	var n int
	if err := d.DB.QueryRowContext(ctx, `SELECT count(*) FROM device_assignment_child WHERE device_id = ? AND `+w, append([]any{id}, args...)...).Scan(&n); err != nil {
		return err
	}
	switch {
	case n > 0:
		return nil
	case p.CanSeeDevice(id):
		return auth.ErrForbidden
	}
	return entity.ErrNotFound
}

func registerPlaces(api huma.API, d *Deps) {
	geo := &geocoder{}
	huma.Register(api, huma.Operation{OperationID: "get-map-config", Method: http.MethodGet, Path: Prefix + "/maps", Tags: []string{"Maps"}, Summary: "Where map tiles come from"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body MapConfig }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			return &struct{ Body MapConfig }{MapConfig{TileURL: d.Cfg.Maps.TileURL, SearchEnabled: d.Cfg.Maps.SearchURL != ""}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "search-address", Method: http.MethodGet, Path: Prefix + "/maps/search", Tags: []string{"Maps"}, Summary: "Find an address (asked by the server, only when the person searches)"},
		func(ctx context.Context, in *struct {
			Q string `query:"q" required:"true" minLength:"3" maxLength:"200"`
		}) (*struct{ Body []GeoResult }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "primitives.edit"); err != nil {
				return nil, crud.Err(err)
			}
			if d.Cfg.Maps.SearchURL == "" {
				return nil, huma.Error404NotFound("address search is turned off")
			}
			r, err := geo.search(ctx, d, in.Q)
			if err != nil {
				return nil, huma.Error502BadGateway(err.Error())
			}
			return &struct{ Body []GeoResult }{r}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "get-location-history", Method: http.MethodGet, Path: Prefix + "/devices/{id}/locations", Tags: []string{"Reports"}, Summary: "Where a device was, and its arrivals and departures"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			From string `query:"from" format:"date-time" doc:"Default: 24 hours before to"`
			To   string `query:"to" format:"date-time" doc:"Default: now"`
		}) (*struct{ Body LocationHistory }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayReportDevice(ctx, p, in.ID); err != nil {
				return nil, crud.Err(err)
			}
			to := d.Now()
			if t, err := time.Parse(time.RFC3339, in.To); err == nil {
				to = t
			}
			from := to.Add(-24 * time.Hour)
			if t, err := time.Parse(time.RFC3339, in.From); err == nil {
				from = t
			}
			// Stored times are UTC with milliseconds, which sort as text.
			a, b := from.UTC().Format("2006-01-02T15:04:05.000Z"), to.UTC().Format("2006-01-02T15:04:05.999Z")
			var out LocationHistory
			var err error
			if out.Points, err = query(ctx, d, func(v *LocationPoint) []any { return []any{&v.Lat, &v.Lon, &v.AccuracyM, &v.At} },
				`SELECT lat, lon, accuracy_m, at FROM (SELECT * FROM location_point WHERE device_id IN (SELECT id FROM device WHERE ?1 IN (id, parent_id)) AND at >= ?2 AND at <= ?3 ORDER BY at DESC LIMIT 5000) ORDER BY at`, in.ID, a, b); err != nil {
				return nil, err
			}
			if out.Events, err = query(ctx, d, func(v *PlaceVisit) []any { return []any{&v.Place, &v.Kind, &v.At} },
				`SELECT p.name, e.kind, e.at FROM place_event e JOIN place p ON p.id = e.place_id WHERE e.device_id IN (SELECT id FROM device WHERE ?1 IN (id, parent_id)) AND e.at >= ?2 AND e.at <= ?3 ORDER BY e.at DESC LIMIT 500`, in.ID, a, b); err != nil {
				return nil, err
			}
			return &struct{ Body LocationHistory }{out}, nil
		})
}
