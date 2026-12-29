package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/notify"
)

// DaySeconds is screen time on one day.
type DaySeconds struct {
	Day           string `json:"day"`
	Seconds       int64  `json:"seconds"`
	SystemSeconds int64  `json:"systemSeconds" doc:"The part of it in apps marked system"`
}

// AppSeconds is screen time in one app over the range.
type AppSeconds struct {
	Package  string `json:"package"`
	Label    string `json:"label,omitempty"`
	Category string `json:"category,omitempty" enum:"game,audio,video,image,social,news,maps,productivity,accessibility"`
	System   bool   `json:"system" doc:"Part of the system: the launcher, the settings, and preinstalled apps without an icon to open them. A preinstalled app that a child can open, such as a browser, isn't"`
	Seconds  int64  `json:"seconds"`
}

// UsageReport is Reports > Usage.
type UsageReport struct {
	Days   []DaySeconds     `json:"days"`
	Apps   []AppSeconds     `json:"apps"`
	Ledger map[string]int64 `json:"ledger" doc:"Seconds by ledger kind (earned, banked, granted, ...)"`
}

// AppTime is a stretch of time in which one app was in front.
type AppTime struct {
	ChildID  string `json:"childId"`
	DeviceID string `json:"deviceId"`
	Device   string `json:"device" doc:"The device's name; empty for who can't see the device"`
	Package  string `json:"package"`
	Label    string `json:"label,omitempty"`
	System   bool   `json:"system" doc:"Part of the system, as in the usage report"`
	Start    string `json:"start" format:"date-time"`
	End      string `json:"end" format:"date-time"`
	Counted  bool   `json:"counted" doc:"The child's time was running. When that changes while an app is open, a new entry starts"`
}

// AppTimes is the timeline of Reports > Usage.
type AppTimes struct {
	Times    []AppTime    `json:"times" doc:"Oldest first"`
	More     bool         `json:"more" doc:"The range has more entries than fit; the newest are left out"`
	Policies []PolicyTime `json:"policies" doc:"Which policies applied when. Known since the server keeps them"`
	Windows  []WindowTime `json:"windows" doc:"Which windows were in force when. Those ahead are as planned now"`
}

// maxAppTimes is some weeks of a child who switches between apps all day.
const maxAppTimes = 20000

// DomainCount is lookups of one domain over the range.
type DomainCount struct {
	Domain  string `json:"domain"`
	Queries int64  `json:"queries"`
	Blocked int64  `json:"blocked"`
}

// Visit is one page a browser opened.
type Visit struct {
	URL     string `json:"url"`
	Host    string `json:"host"`
	Browser string `json:"browser"`
	At      string `json:"at"`
}

// Call is one phone call.
type Call struct {
	Number    string `json:"number"`
	Direction string `json:"direction"`
	StartedAt string `json:"startedAt"`
	Seconds   int64  `json:"seconds"`
	Emergency bool   `json:"emergency"`
}

// ActivityReport is Reports > Activity (newest 500 visits and calls).
type ActivityReport struct {
	Domains []DomainCount `json:"domains"`
	Visits  []Visit       `json:"visits"`
	Calls   []Call        `json:"calls"`
}

// LearningDay is questions answered on one day.
type LearningDay struct {
	Day             string `json:"day"`
	Correct         int64  `json:"correct"`
	Wrong           int64  `json:"wrong"`
	Skipped         int64  `json:"skipped"`
	CreditedSeconds int64  `json:"creditedSeconds"`
}

// LearningType is one game over the range.
type LearningType struct {
	Type    string `json:"type" doc:"The game's key"`
	Correct int64  `json:"correct"`
	Wrong   int64  `json:"wrong"`
	Skipped int64  `json:"skipped"`
}

// LearningReport is Reports > Learning.
type LearningReport struct {
	Days  []LearningDay  `json:"days"`
	Types []LearningType `json:"types"`
	// Rounds can be replayed: they hold the game version, the seed, the grade and what the child did.
	Rounds []games.Session `json:"rounds" doc:"Newest first, at most 500"`
}

type ReportIn struct {
	ChildID string `query:"childId" required:"true"`
	ReportDays
}

// ReportDays is the range of a report.
type ReportDays struct {
	From string `query:"from" format:"date" doc:"Default: six days before to"`
	To   string `query:"to" format:"date" doc:"Default: today"`
	TZ   string `query:"tz" doc:"Time zone of the days, e.g. America/Toronto. Default: the caller's personal setting, else the server's"`
}

// daySpan is a range of whole days: as dates for tables kept per day, and as
// UTC times for tables with exact times.
type daySpan struct {
	From, End     string // first day and the day after the last one
	Since, Before string
	loc           *time.Location
}

func newSpan(from, end time.Time, loc *time.Location) daySpan {
	at := func(t time.Time) string {
		return entity.Timestamp(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc))
	}
	return daySpan{from.Format(time.DateOnly), end.Format(time.DateOnly), at(from), at(end), loc}
}

func (in *ReportDays) span(now time.Time, userTZ string) (daySpan, error) {
	loc := time.Local
	if in.TZ != "" {
		l, err := time.LoadLocation(in.TZ)
		if err != nil {
			return daySpan{}, unprocessable("unknown time zone %q", in.TZ)
		}
		loc = l
	} else if l, err := time.LoadLocation(userTZ); err == nil && userTZ != "" {
		loc = l
	}
	to := now.In(loc)
	if in.To != "" {
		t, err := time.Parse(time.DateOnly, in.To)
		if err != nil {
			return daySpan{}, unprocessable("to is not a date")
		}
		to = t
	}
	from := to.AddDate(0, 0, -6)
	if in.From != "" {
		t, err := time.Parse(time.DateOnly, in.From)
		if err != nil {
			return daySpan{}, unprocessable("from is not a date")
		}
		from = t
	}
	return newSpan(from, to.AddDate(0, 0, 1), loc), nil
}

func query[T any](ctx context.Context, d *Deps, scan func(*T) []any, q string, args ...any) ([]T, error) {
	rows, err := d.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := rows.Scan(scan(&v)...); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func registerReports(api huma.API, d *Deps) {
	tags := []string{"Reports"}
	check := func(ctx context.Context, in *ReportDays, children ...string) (daySpan, error) {
		p, err := signedIn(ctx)
		if err != nil {
			return daySpan{}, err
		}
		if err := auth.Require(p, "reports.view"); err != nil {
			return daySpan{}, crud.Err(err)
		}
		for _, id := range children {
			if err := d.mayChild(p, "reports.view", id); err != nil {
				return daySpan{}, crud.Err(err)
			}
		}
		var tz string
		if err := d.DB.QueryRowContext(ctx, `SELECT timezone FROM user WHERE id = ?`, p.UserID).Scan(&tz); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return daySpan{}, err
		}
		return in.span(d.Now(), tz)
	}

	huma.Register(api, huma.Operation{OperationID: "report-usage", Method: http.MethodGet, Path: Prefix + "/reports/usage", Tags: tags, Summary: "Screen time by day and app, of one child or of several together"},
		func(ctx context.Context, in *struct {
			ChildIDs []string `query:"childId,explode" required:"true" minItems:"1" maxItems:"100" doc:"Repeat it to add up several children"`
			ReportDays
		}) (*struct{ Body UsageReport }, error) {
			span, err := check(ctx, &in.ReportDays, in.ChildIDs...)
			if err != nil {
				return nil, err
			}
			ids, err := json.Marshal(in.ChildIDs)
			if err != nil {
				return nil, err
			}
			const theirs = `child_id IN (SELECT value FROM json_each(?))`
			var r UsageReport
			if r.Days, err = query(ctx, d, func(v *DaySeconds) []any { return []any{&v.Day, &v.Seconds, &v.SystemSeconds} },
				`SELECT u.day, sum(u.seconds), sum(iif(`+devices.PartOfSystem+`, u.seconds, 0)) FROM usage_daily u LEFT JOIN app a ON a.package_name = u.package_name
				 WHERE u.`+theirs+` AND u.day >= ? AND u.day < ? GROUP BY u.day ORDER BY u.day`, string(ids), span.From, span.End); err != nil {
				return nil, err
			}
			if r.Apps, err = query(ctx, d, func(v *AppSeconds) []any { return []any{&v.Package, &v.Label, &v.Category, &v.System, &v.Seconds} },
				`SELECT u.package_name, coalesce(a.label, ''), coalesce(a.category, ''), `+devices.PartOfSystem+`, sum(u.seconds) AS s FROM usage_daily u LEFT JOIN app a ON a.package_name = u.package_name
				 WHERE u.`+theirs+` AND u.day >= ? AND u.day < ? GROUP BY u.package_name ORDER BY s DESC`, string(ids), span.From, span.End); err != nil {
				return nil, err
			}
			type kind struct {
				K string
				S int64
			}
			kinds, err := query(ctx, d, func(v *kind) []any { return []any{&v.K, &v.S} },
				`SELECT kind, sum(seconds) FROM time_ledger WHERE `+theirs+` AND occurred_at >= ? AND occurred_at < ? GROUP BY kind`, string(ids), span.Since, span.Before)
			if err != nil {
				return nil, err
			}
			r.Ledger = map[string]int64{}
			for _, k := range kinds {
				r.Ledger[k.K] = k.S
			}
			// What was used on two devices at once was used once.
			if r.Ledger["used"] > 0 {
				since, err := time.Parse(time.RFC3339, span.Since)
				if err != nil {
					return nil, err
				}
				r.Ledger["used"] = 0
				for _, child := range in.ChildIDs {
					list, err := onceUsed(ctx, d.DB, child, since)
					if err != nil {
						return nil, err
					}
					for _, u := range list {
						if u.Kind == "used" && entity.Timestamp(u.At) < span.Before {
							r.Ledger["used"] += u.Seconds
						}
					}
				}
			}
			// Time that was taken back wasn't earned.
			if back := r.Ledger["revoked"] + r.Ledger["revoked_window"]; back > 0 {
				r.Ledger["earned"] = max(r.Ledger["earned"]-back, 0)
				r.Ledger["revoked"] = back
			}
			delete(r.Ledger, "revoked_window")
			return &struct{ Body UsageReport }{r}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "report-app-times", Method: http.MethodGet, Path: Prefix + "/reports/app-times", Tags: tags, Summary: "When apps were in front, whether the child's time was running, and which policies and windows applied"},
		func(ctx context.Context, in *struct {
			ChildIDs []string `query:"childId,explode" required:"true" minItems:"1" maxItems:"100" doc:"Repeat it for several children"`
			ReportDays
		}) (*struct{ Body AppTimes }, error) {
			span, err := check(ctx, &in.ReportDays, in.ChildIDs...)
			if err != nil {
				return nil, err
			}
			ids, err := json.Marshal(in.ChildIDs)
			if err != nil {
				return nil, err
			}
			since, err := time.Parse(time.RFC3339, span.Since)
			if err != nil {
				return nil, err
			}
			// No entry is longer than a day, which keeps the index useful.
			list, err := query(ctx, d, func(v *AppTime) []any {
				return []any{&v.ChildID, &v.DeviceID, &v.Device, &v.Package, &v.Label, &v.System, &v.Start, &v.End, &v.Counted}
			}, `SELECT u.child_id, u.device_id, d.name, u.package_name, coalesce(a.label, ''), `+devices.PartOfSystem+`, u.started_at, u.ended_at, u.counted
				FROM app_time u JOIN device d ON d.id = u.device_id LEFT JOIN app a ON a.package_name = u.package_name
				WHERE u.child_id IN (SELECT value FROM json_each(?)) AND u.started_at >= ? AND u.started_at < ? AND u.ended_at > ? ORDER BY u.started_at LIMIT ?`,
				string(ids), entity.Timestamp(since.Add(-24*time.Hour)), span.Before, span.Since, maxAppTimes+1)
			if err != nil {
				return nil, err
			}
			more := len(list) > maxAppTimes
			policies, windows, err := d.ruleTimes(ctx, string(ids), span.Since, span.Before)
			if err != nil {
				return nil, err
			}
			// What runs a child's day may be shared with others: names go only to who may see the thing.
			p := auth.FromContext(ctx)
			for i := range list {
				if !p.CanSeeDevice(list[i].DeviceID) {
					list[i].Device = ""
				}
			}
			known := func(child string) bool { return p.Can("policies.view") || p.CanChild("children.view", child) }
			for i := range policies {
				if v := &policies[i]; !known(v.ChildID) {
					v.Name = ""
					for n := range v.Triggers {
						v.Triggers[n].Name = ""
					}
				}
			}
			for i := range windows {
				if !known(windows[i].ChildID) {
					windows[i].Name = ""
				}
			}
			return &struct{ Body AppTimes }{AppTimes{list[:min(len(list), maxAppTimes)], more, policies, windows}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "report-activity", Method: http.MethodGet, Path: Prefix + "/reports/activity", Tags: tags, Summary: "A child's domains, web pages and calls"},
		func(ctx context.Context, in *ReportIn) (*struct{ Body ActivityReport }, error) {
			span, err := check(ctx, &in.ReportDays, in.ChildID)
			if err != nil {
				return nil, err
			}
			var r ActivityReport
			if r.Domains, err = query(ctx, d, func(v *DomainCount) []any { return []any{&v.Domain, &v.Queries, &v.Blocked} },
				`SELECT domain, sum(queries) AS n, sum(blocked) FROM dns_daily WHERE child_id = ? AND day >= ? AND day < ? GROUP BY domain ORDER BY n DESC LIMIT 500`, in.ChildID, span.From, span.End); err != nil {
				return nil, err
			}
			if r.Visits, err = query(ctx, d, func(v *Visit) []any { return []any{&v.URL, &v.Host, &v.Browser, &v.At} },
				`SELECT url, host, browser, visited_at FROM web_visit WHERE child_id = ? AND visited_at >= ? AND visited_at < ? ORDER BY visited_at DESC LIMIT 500`, in.ChildID, span.Since, span.Before); err != nil {
				return nil, err
			}
			if r.Calls, err = query(ctx, d, func(v *Call) []any {
				return []any{&v.Number, &v.Direction, &v.StartedAt, &v.Seconds, &v.Emergency}
			}, `SELECT number, direction, started_at, duration_s, emergency FROM call_log WHERE child_id = ? AND started_at >= ? AND started_at < ? ORDER BY started_at DESC LIMIT 500`, in.ChildID, span.Since, span.Before); err != nil {
				return nil, err
			}
			return &struct{ Body ActivityReport }{r}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "report-learning", Method: http.MethodGet, Path: Prefix + "/reports/learning", Tags: tags, Summary: "A child's questions by day and type"},
		func(ctx context.Context, in *struct {
			ReportIn
			Rounds string `query:"rounds" enum:"all,earning,free" default:"all" doc:"Only rounds that earn time, or only those played as free time"`
		}) (*struct{ Body LearningReport }, error) {
			span, err := check(ctx, &in.ReportDays, in.ChildID)
			if err != nil {
				return nil, err
			}
			only := map[string]string{"earning": " AND NOT arcade", "free": " AND arcade"}[in.Rounds]
			const outcome = `iif(skipped, 'skipped', iif(passed, 'correct', 'wrong'))`
			var r LearningReport
			// Grouped here because SQLite does not know time zones.
			type attempt struct {
				At, Outcome string
				Credited    int64
			}
			list, err := query(ctx, d, func(v *attempt) []any { return []any{&v.At, &v.Outcome, &v.Credited} },
				`SELECT played_at, `+outcome+`, awarded_seconds FROM custom_game_session WHERE child_id = ? AND NOT revoked AND played_at >= ? AND played_at < ?`+only+` ORDER BY played_at`, in.ChildID, span.Since, span.Before)
			if err != nil {
				return nil, err
			}
			r.Days = []LearningDay{}
			for _, a := range list {
				t, err := time.Parse(time.RFC3339Nano, a.At)
				if err != nil {
					continue
				}
				day := t.In(span.loc).Format(time.DateOnly)
				if n := len(r.Days); n == 0 || r.Days[n-1].Day != day {
					r.Days = append(r.Days, LearningDay{Day: day})
				}
				v := &r.Days[len(r.Days)-1]
				v.CreditedSeconds += a.Credited
				switch a.Outcome {
				case "correct":
					v.Correct++
				case "wrong":
					v.Wrong++
				case "skipped":
					v.Skipped++
				}
			}
			if r.Types, err = query(ctx, d, func(v *LearningType) []any { return []any{&v.Type, &v.Correct, &v.Wrong, &v.Skipped} },
				`SELECT game_id, sum(passed), sum(NOT passed AND NOT skipped), sum(skipped) FROM custom_game_session
				WHERE child_id = ? AND NOT revoked AND played_at >= ? AND played_at < ?`+only+` GROUP BY game_id ORDER BY game_id`, in.ChildID, span.Since, span.Before); err != nil {
				return nil, err
			}
			for i := range r.Types {
				r.Types[i].Type = games.KeyOf(r.Types[i].Type)
			}
			if r.Rounds, err = d.Games.Sessions(ctx, in.ChildID, "", in.Rounds, span.Since, span.Before, 500); err != nil {
				return nil, err
			}
			return &struct{ Body LearningReport }{r}, nil
		})
}

// WeeklySummary sends each child's week to the notification targets once, from
// Sunday 18:00 server time.
func (d *Deps) WeeklySummary(ctx context.Context) error {
	now := d.Now()
	if now.Weekday() != time.Sunday || now.Hour() < 18 {
		return nil
	}
	y, w := now.ISOWeek()
	week := fmt.Sprintf("%d-%02d", y, w)
	var sent string
	if _, err := GetSetting(ctx, d.DB, "summary.week", &sent); err != nil || sent == week {
		return err
	}
	type row struct {
		ID, Name        string
		Seconds, Earned int64
	}
	week1 := newSpan(now.AddDate(0, 0, -6), now, now.Location())
	children, err := query(ctx, d, func(v *row) []any { return []any{&v.ID, &v.Name, &v.Seconds, &v.Earned} },
		`SELECT c.id, c.name,
			(SELECT coalesce(sum(seconds), 0) FROM usage_daily WHERE child_id = c.id AND day >= ?),
			(SELECT coalesce(sum(iif(kind = 'earned', seconds, -seconds)), 0) FROM time_ledger WHERE child_id = c.id AND kind IN ('earned', 'revoked', 'revoked_window') AND occurred_at >= ?)
		FROM child c`, week1.From, week1.Since)
	if err != nil {
		return err
	}
	for _, c := range children {
		m := notify.Message{Event: "summary.weekly", ChildID: c.ID, Args: notify.Args{"child": c.Name, "used": notify.Span(time.Duration(c.Seconds) * time.Second)}, URL: "/reports/usage?child=" + c.ID}
		if c.Earned > 0 {
			m.Text, m.Args["earned"] = "summary.weekly_earned", notify.Span(time.Duration(c.Earned)*time.Second)
		}
		d.Tell(m)
	}
	return PutSetting(ctx, d.DB, "summary.week", "", week, now)
}
