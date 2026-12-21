package device

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/notify"
)

// Event is something that happened on a device. Which fields matter depends on Type.
type Event struct {
	Type    string `json:"type" enum:"usage,dns,web,call,attempt,time_request,chore_done,app_request,overuse,location,place,server_untrusted"`
	ChildID string `json:"childId,omitempty" doc:"Required except for call, location, place and server_untrusted"`
	At      string `json:"at,omitempty" format:"date-time" doc:"Default: now"`
	Day     string `json:"day,omitempty" format:"date" doc:"usage, dns, chore_done: the device's local day"`
	Seq     int64  `json:"seq,omitempty" doc:"web, call, attempt: the device's own id, so re-uploads are ignored"`

	Package string `json:"package,omitempty" maxLength:"255"`
	Label   string `json:"label,omitempty" maxLength:"200"`
	Seconds int    `json:"seconds,omitempty" minimum:"0" doc:"usage: total for the day; overuse: seconds over"`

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

	GameID   string `json:"gameId,omitempty"`
	Question string `json:"question,omitempty" maxLength:"100" doc:"attempt: question type"`
	Grade    string `json:"grade,omitempty" maxLength:"4"`
	Seed     int64  `json:"seed,omitempty"`
	Prompt   string `json:"prompt,omitempty" maxLength:"2000"`
	Expected string `json:"expected,omitempty" maxLength:"500"`
	Given    string `json:"given,omitempty" maxLength:"500"`
	Outcome  string `json:"outcome,omitempty" enum:",correct,wrong,skipped"`
	Arcade   bool   `json:"arcade,omitempty"`
	Credited int    `json:"creditedSeconds,omitempty" minimum:"0"`
	AnswerMs int    `json:"answerMs,omitempty" minimum:"0"`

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

func registerEvents(api huma.API, d *Deps, tags []string) {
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
					case "call", "location", "place", "server_untrusted":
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
				d.Tell(m)
			}
			if newest != nil {
				if _, err := d.Devices.SetLocation(ctx, dev, *newest); err != nil {
					return nil, err
				}
			}
			if res.Accepted > 0 {
				d.Devices.Uploaded(ctx, dev)
				if d.Hub != nil {
					d.Hub.Event("device.events", map[string]string{"deviceId": dev})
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
		who := child
		if who == "" {
			who = "Someone"
		}
		return &notify.Message{Event: "call.emergency", ChildID: e.ChildID, Urgency: "high", Title: who + " made an emergency call", DeviceID: dev, Body: "Number " + e.Number + ".", URL: "/reports"}, nil
	case "attempt":
		if e.Seq == 0 || e.Outcome == "" || (e.Arcade && e.Credited != 0) {
			return nil, errInvalid
		}
		var game any
		if e.GameID != "" {
			game = e.GameID
		}
		_, err := exec(`INSERT OR IGNORE INTO question_attempt (id, child_id, device_id, device_seq, game_id, type, grade, seed, prompt, expected, given, outcome, arcade, credited_seconds, answer_ms, answered_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, ids.New(), e.ChildID, dev, e.Seq, game, e.Question, e.Grade, e.Seed, e.Prompt, e.Expected, e.Given, e.Outcome, e.Arcade, e.Credited, e.AnswerMs, ts)
		return nil, err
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
		if _, err := exec(`INSERT INTO time_request (id, child_id, device_id, minutes, reason) VALUES (?, ?, ?, ?, ?)`, ids.New(), e.ChildID, dev, e.Minutes, e.Reason); err != nil {
			return nil, err
		}
		return &notify.Message{Event: "time.requested", ChildID: e.ChildID, Title: child + " asks for more time", Body: strconv.Itoa(e.Minutes) + " minutes. " + e.Reason, URL: "/children/requests"}, nil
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
		return &notify.Message{Event: "chore.ticked", ChildID: e.ChildID, Title: child + " ticked a chore", Body: name, URL: "/children/requests"}, nil
	case "app_request":
		if e.Package == "" {
			return nil, errInvalid
		}
		n, err := exec(`INSERT INTO app_request (id, child_id, device_id, package_name, label) SELECT ?, ?, ?, ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM app_request WHERE child_id = ? AND package_name = ? AND status = 'pending')`,
			ids.New(), e.ChildID, dev, e.Package, e.Label, e.ChildID, e.Package)
		if err != nil || n == 0 {
			return nil, err
		}
		app := e.Label
		if app == "" {
			app = e.Package
		}
		return &notify.Message{Event: "app.requested", ChildID: e.ChildID, Title: child + " asks to install an app", Body: app, URL: "/children/requests"}, nil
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
		who, event, verb := child, "place.arrived", " arrived at "
		if who == "" {
			who = "A device"
		}
		if e.Transition == "leave" {
			event, verb = "place.left", " left "
		}
		return &notify.Message{Event: event, ChildID: e.ChildID, DeviceID: dev, Title: who + verb + place, Body: who + verb + place + ".", URL: "/reports/location"}, nil
	case "server_untrusted":
		// One alert a day per device is enough.
		n, err := exec(`INSERT INTO audit_log (id, actor_kind, actor_id, action, target, at) SELECT ?, 'device', ?, 'device.server_untrusted', ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM audit_log WHERE action = 'device.server_untrusted' AND actor_id = ? AND at > ?)`,
			ids.New(), dev, "device/"+dev, entity.Timestamp(d.Now()), dev, entity.Timestamp(d.Now().Add(-24*time.Hour)))
		if err != nil || n == 0 {
			return nil, err
		}
		return &notify.Message{Event: "device.server_untrusted", DeviceID: dev, Urgency: "high", Title: "A device could not verify the server",
			Body: "Something answered in the server's place. Check the device's network.", URL: "/devices"}, nil
	case "overuse":
		return &notify.Message{Event: "time.overuse", ChildID: e.ChildID, Title: child + " used more time than allowed", Body: strconv.Itoa(e.Seconds/60) + " minutes over, while offline.", URL: "/children"}, nil
	}
	return nil, errInvalid
}
