package device

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/notify"
)

// Event is something that happened on a device. Which fields matter depends on Type.
type Event struct {
	Type    string `json:"type" enum:"usage,app_time,dns,web,call,time_request,chore_done,app_request,overuse,earning_revoked,location,place,server_untrusted,home_failed"`
	ChildID string `json:"childId,omitempty" doc:"Required except for call, location, place, server_untrusted and home_failed"`
	At      string `json:"at,omitempty" format:"date-time" doc:"Default: now. app_time: when the app came to the front"`
	Day     string `json:"day,omitempty" format:"date" doc:"usage, dns, chore_done: the device's local day"`
	Seq     int64  `json:"seq,omitempty" doc:"web, call: the device's own id, so re-uploads are ignored"`

	Package string `json:"package,omitempty" maxLength:"255"`
	Label   string `json:"label,omitempty" maxLength:"200"`
	Seconds int    `json:"seconds,omitempty" minimum:"0" doc:"usage: total for the day; app_time: how long it has been in front, at most a day; overuse: seconds over; earning_revoked: seconds taken back"`

	Counted bool `json:"counted,omitempty" doc:"app_time: the child's time was running"`

	Domain  string `json:"domain,omitempty" maxLength:"253"`
	App     string `json:"app,omitempty" maxLength:"255"`
	Queries int    `json:"queries,omitempty" minimum:"0"`
	Blocked int    `json:"blocked,omitempty" minimum:"0"`

	URL     string `json:"url,omitempty" maxLength:"2000"`
	Browser string `json:"browser,omitempty" maxLength:"100"`

	Number    string `json:"number,omitempty" maxLength:"40"`
	Direction string `json:"direction,omitempty" enum:",incoming,outgoing,missed,rejected,blocked"`
	Duration  int    `json:"durationS,omitempty" minimum:"0"`
	Emergency bool   `json:"emergency,omitempty"`

	Questions int `json:"questions,omitempty" minimum:"0" doc:"earning_revoked: how many answers were revoked"`

	Minutes int    `json:"minutes,omitempty" minimum:"0" maximum:"240"`
	Reason  string `json:"reason,omitempty" maxLength:"500"`
	ChoreID string `json:"choreId,omitempty"`

	Lat        *float64 `json:"lat,omitempty" minimum:"-90" maximum:"90"`
	Lon        *float64 `json:"lon,omitempty" minimum:"-180" maximum:"180"`
	AccuracyM  *float64 `json:"accuracyM,omitempty" minimum:"0"`
	History    bool     `json:"history,omitempty" doc:"location: also keep it in the location history (device.location_history)"`
	PlaceID    string   `json:"placeId,omitempty"`
	Transition string   `json:"transition,omitempty" enum:",arrive,leave"`
}

// EventsResult counts what was stored; the rest was invalid for this device.
type EventsResult struct {
	Accepted int `json:"accepted"`
	Rejected int `json:"rejected"`
}

// tellQuota keeps a device that was tampered with from flooding phones and mailboxes: 40 messages
// in ten minutes, and as many emergency calls beside them. What happened is stored all the same.
type tellQuota struct {
	mu sync.Mutex
	at map[string][]time.Time
}

func (q *tellQuota) take(dev string, emergency bool) bool {
	if emergency {
		dev += "!"
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.at[dev] = slices.DeleteFunc(q.at[dev], func(t time.Time) bool { return time.Since(t) >= 10*time.Minute })
	if len(q.at[dev]) >= 40 {
		return false
	}
	q.at[dev] = append(q.at[dev], time.Now())
	return true
}

func registerEvents(api huma.API, d *Deps, tags []string) {
	quota := &tellQuota{at: map[string][]time.Time{}}
	huma.Register(api, huma.Operation{OperationID: "device-events", Method: http.MethodPost, Path: Prefix + "/events", Tags: tags, Summary: "Upload what happened on the device"},
		func(ctx context.Context, in *struct {
			Body struct {
				Events []Event `json:"events" maxItems:"2000"`
			}
		}) (*struct{ Body EventsResult }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			allowed, err := childrenOf(ctx, d.DB, dev)
			if err != nil {
				return nil, err
			}
			var tell []notify.Message
			var res EventsResult
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			var newest *devices.Location
			for _, e := range in.Body.Events {
				name, ok := allowed[e.ChildID]
				if !ok {
					switch e.Type {
					case "call", "location", "place", "server_untrusted", "home_failed":
						// Kept without a child: the child may have left this device
						// since, and an emergency call must never be lost.
						e.ChildID = ""
					default:
						res.Rejected++
						continue
					}
				}
				m, err := store1(ctx, tx, d, dev, name, e)
				if err != nil {
					res.Rejected++
					continue
				}
				res.Accepted++
				if e.Type == "location" {
					at := eventTime(d, e)
					if l := (devices.Location{Lat: *e.Lat, Lon: *e.Lon, AccuracyM: e.AccuracyM, At: at.UTC().Format(time.RFC3339)}); newest == nil || l.At > newest.At {
						newest = &l
					}
				}
				if m != nil {
					tell = append(tell, *m)
				}
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			for _, m := range tell {
				if quota.take(dev, m.Event == "call.emergency") {
					d.Tell(m)
				}
			}
			if newest != nil {
				if _, err := d.Devices.SetLocation(ctx, dev, *newest); err != nil {
					return nil, err
				}
			}
			if res.Accepted > 0 {
				d.Devices.Uploaded(ctx, dev)
				if d.Hub != nil {
					d.Hub.EventDevice("device.events", map[string]string{"deviceId": dev}, dev)
				}
			}
			return &struct{ Body EventsResult }{res}, nil
		})
}

// childrenOf is the children assigned to a device, id to name.
func childrenOf(ctx context.Context, db *sql.DB, dev string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT c.id, c.name FROM child c WHERE c.id IN
		(SELECT child_id FROM device_assignment_child WHERE device_id = ?
		 UNION SELECT default_child_id FROM device_assignment WHERE device_id = ?)`, dev, dev)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

var errInvalid = huma.Error422UnprocessableEntity("invalid event")

func eventTime(d *Deps, e Event) time.Time {
	now := d.Now()
	// A device clock that runs ahead must not put events in the future.
	if t, err := time.Parse(time.RFC3339, e.At); err == nil && t.Before(now) {
		return t
	}
	return now
}

// store1 writes one event and returns the notification it calls for.
func store1(ctx context.Context, tx *sql.Tx, d *Deps, dev, child string, e Event) (*notify.Message, error) {
	if e.At != "" {
		if _, err := time.Parse(time.RFC3339, e.At); err != nil {
			return nil, err
		}
	}
	at := eventTime(d, e)
	ts := entity.Timestamp(at)
	var childID any
	if e.ChildID != "" {
		childID = e.ChildID
	}
	day := e.Day
	if day == "" {
		day = at.UTC().Format(time.DateOnly)
	}
	// It is already tomorrow somewhere, but nowhere the day after. Such rows would never expire.
	if day > d.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly) {
		return nil, errInvalid
	}
	exec := func(q string, args ...any) (int64, error) {
		r, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return 0, err
		}
		return r.RowsAffected()
	}
	switch e.Type {
	case "usage":
		if e.Package == "" {
			return nil, errInvalid
		}
		_, err := exec(`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET seconds = max(seconds, excluded.seconds)`, dev, e.ChildID, day, e.Package, e.Seconds)
		return nil, err
	case "app_time":
		// Not eventTime: sent again as it grows, a span must keep its start.
		start, err := time.Parse(time.RFC3339, e.At)
		if err != nil || e.Package == "" || e.Seconds < 1 || e.Seconds > 24*3600 || start.After(d.Now().Add(24*time.Hour)) {
			return nil, errInvalid
		}
		_, err = exec(`INSERT INTO app_time (device_id, child_id, package_name, started_at, ended_at, counted) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET ended_at = max(ended_at, excluded.ended_at)`,
			dev, e.ChildID, e.Package, entity.Timestamp(start), entity.Timestamp(start.Add(time.Duration(e.Seconds)*time.Second)), e.Counted)
		return nil, err
	case "dns":
		if e.Domain == "" {
			return nil, errInvalid
		}
		_, err := exec(`INSERT INTO dns_daily (device_id, child_id, day, domain, app, queries, blocked) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET queries = max(queries, excluded.queries), blocked = max(blocked, excluded.blocked)`,
			dev, e.ChildID, day, strings.ToLower(e.Domain), e.App, e.Queries, e.Blocked)
		return nil, err
	case "web":
		u, err := url.Parse(e.URL)
		if err != nil || u.Host == "" || e.Seq == 0 {
			return nil, errInvalid
		}
		_, err = exec(`INSERT OR IGNORE INTO web_visit (id, child_id, device_id, device_seq, url, host, browser, visited_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New(), e.ChildID, dev, e.Seq, e.URL, u.Hostname(), e.Browser, ts)
		return nil, err
	case "call":
		if e.Direction == "" || e.Seq == 0 {
			return nil, errInvalid
		}
		n, err := exec(`INSERT OR IGNORE INTO call_log (id, device_id, device_call_id, child_id, number, direction, started_at, duration_s, emergency) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New(), dev, e.Seq, childID, e.Number, e.Direction, ts, e.Duration, e.Emergency)
		if err != nil || n == 0 || !e.Emergency {
			return nil, err
		}
		return &notify.Message{Event: "call.emergency", ChildID: e.ChildID, Urgency: "high", DeviceID: dev, Args: notify.Args{"child": notify.NameOr(child, "someone"), "number": e.Number}, URL: "/reports/activity?child=" + e.ChildID}, nil
	case "time_request":
		if e.Minutes < 1 {
			return nil, errInvalid
		}
		var pending int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM time_request WHERE child_id = ? AND status = 'pending'`, e.ChildID).Scan(&pending); err != nil {
			return nil, err
		}
		if pending > 0 {
			return nil, errInvalid
		}
		id := ids.New()
		if _, err := exec(`INSERT INTO time_request (id, child_id, device_id, minutes, reason) VALUES (?, ?, ?, ?, ?)`, id, e.ChildID, dev, e.Minutes, e.Reason); err != nil {
			return nil, err
		}
		return &notify.Message{Event: "time.requested", ChildID: e.ChildID, Args: notify.Args{"child": child, "time": notify.Count{N: e.Minutes, Unit: "minutes"}, "reason": e.Reason},
			URL: "/children/requests?request=" + id, Actions: notify.Answer("/api/v1/requests/time/" + id)}, nil
	case "chore_done":
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT c.name FROM chore c JOIN chore_child cc ON cc.chore_id = c.id WHERE c.id = ? AND cc.child_id = ?`, e.ChoreID, e.ChildID).Scan(&name); err != nil {
			return nil, err
		}
		n, err := exec(`INSERT INTO chore_done (id, chore_id, child_id, device_id, day) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET status = 'pending', device_id = excluded.device_id, decided_by = NULL, decided_at = NULL WHERE status = 'denied'`, ids.New(), e.ChoreID, e.ChildID, dev, day)
		if err != nil || n == 0 {
			return nil, err
		}
		var id string // the row may be an earlier one, ticked again
		if err := tx.QueryRowContext(ctx, `SELECT id FROM chore_done WHERE chore_id = ? AND child_id = ? AND day = ?`, e.ChoreID, e.ChildID, day).Scan(&id); err != nil {
			return nil, err
		}
		return &notify.Message{Event: "chore.ticked", ChildID: e.ChildID, Args: notify.Args{"child": child, "chore": name},
			URL: "/children/requests?request=" + id, Actions: notify.Answer("/api/v1/requests/chores/" + id)}, nil
	case "app_request":
		if e.Package == "" {
			return nil, errInvalid
		}
		id := ids.New()
		n, err := exec(`INSERT INTO app_request (id, child_id, device_id, package_name, label) SELECT ?, ?, ?, ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM app_request WHERE child_id = ? AND package_name = ? AND status = 'pending')`,
			id, e.ChildID, dev, e.Package, e.Label, e.ChildID, e.Package)
		if err != nil || n == 0 {
			return nil, err
		}
		app := e.Label
		if app == "" {
			app = e.Package
		}
		return &notify.Message{Event: "app.requested", ChildID: e.ChildID, Args: notify.Args{"child": child, "app": app}, URL: "/children/requests?request=" + id,
			// Approving needs a software group to add it to, which is chosen on the page.
			Actions: []notify.Action{{Word: "choose_group", URL: "/children/requests?request=" + id}, notify.Answer("/api/v1/requests/apps/" + id)[1]}}, nil
	case "location":
		if e.Lat == nil || e.Lon == nil {
			return nil, errInvalid
		}
		if !e.History {
			return nil, nil // only the newest position is kept
		}
		_, err := exec(`INSERT INTO location_point (id, device_id, child_id, lat, lon, accuracy_m, at) SELECT ?, ?, ?, ?, ?, ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM location_point WHERE device_id = ? AND at = ?)`,
			ids.New(), dev, childID, *e.Lat, *e.Lon, e.AccuracyM, ts, dev, ts)
		return nil, err
	case "place":
		if e.Transition == "" {
			return nil, errInvalid
		}
		var place string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM place WHERE id = ?`, e.PlaceID).Scan(&place); err != nil {
			return nil, err
		}
		n, err := exec(`INSERT INTO place_event (id, place_id, device_id, child_id, kind, at) SELECT ?, ?, ?, ?, ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM place_event WHERE device_id = ? AND place_id = ? AND kind = ? AND at = ?)`,
			ids.New(), e.PlaceID, dev, childID, e.Transition, ts, dev, e.PlaceID, e.Transition, ts)
		if err != nil || n == 0 {
			return nil, err
		}
		event := "place.arrived"
		if e.Transition == "leave" {
			event = "place.left"
		}
		return &notify.Message{Event: event, ChildID: e.ChildID, DeviceID: dev, Args: notify.Args{"child": notify.NameOr(child, "a_device"), "place": place}, URL: "/reports/location?device=" + dev}, nil
	case "server_untrusted", "home_failed":
		// One alert a day per device is enough.
		event, urgency := "device."+e.Type, "high"
		if e.Type == "home_failed" {
			urgency = ""
		}
		n, err := exec(`INSERT INTO audit_log (id, actor_kind, actor_id, action, target, at) SELECT ?, 'device', ?, ?, ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM audit_log WHERE action = ? AND actor_id = ? AND at > ?)`,
			ids.New(), dev, event, "device/"+dev, entity.Timestamp(d.Now()), event, dev, entity.Timestamp(d.Now().Add(-24*time.Hour)))
		if err != nil || n == 0 {
			return nil, err
		}
		return &notify.Message{Event: event, DeviceID: dev, Urgency: urgency, Args: notify.Args{"device": deviceName(ctx, tx, dev)}, URL: "/devices?open=device:" + dev}, nil
	case "earning_revoked":
		return &notify.Message{Event: "earning.revoked", ChildID: e.ChildID, URL: "/reports/learning?child=" + e.ChildID,
			Args: notify.Args{"child": child, "questions": notify.Count{N: e.Questions, Unit: "questions"}, "time": notify.Span(time.Duration(e.Seconds) * time.Second)}}, nil
	case "overuse":
		return &notify.Message{Event: "time.overuse", ChildID: e.ChildID, Args: notify.Args{"child": child, "time": notify.Count{N: e.Seconds / 60, Unit: "minutes"}}, URL: "/children?open=child:" + e.ChildID}, nil
	}
	return nil, errInvalid
}
