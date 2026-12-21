package v1

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/notify"
)

// DaySeconds is screen time on one day.
type DaySeconds struct {
	Day     string `json:"day"`
	Seconds int64  `json:"seconds"`
}

// AppSeconds is screen time in one app over the range.
type AppSeconds struct {
	Package string `json:"package"`
	Seconds int64  `json:"seconds"`
}

// UsageReport is Reports > Usage.
type UsageReport struct {
	Days   []DaySeconds     `json:"days"`
	Apps   []AppSeconds     `json:"apps"`
	Ledger map[string]int64 `json:"ledger" doc:"Seconds by ledger kind (earned, banked, granted, ...)"`
}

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

// LearningType is one question type over the range.
type LearningType struct {
	Type    string `json:"type"`
	Correct int64  `json:"correct"`
	Wrong   int64  `json:"wrong"`
	Skipped int64  `json:"skipped"`
}

// LearningReport is Reports > Learning.
type LearningReport struct {
	Days  []LearningDay  `json:"days"`
	Types []LearningType `json:"types"`
}

type reportIn struct {
	ChildID string `query:"childId" required:"true"`
	From    string `query:"from" format:"date" doc:"Default: six days before to"`
	To      string `query:"to" format:"date" doc:"Default: today"`
}

// span returns the first day and the day after the last one.
func (in *reportIn) span(now time.Time) (string, string, error) {
	to := now.UTC()
	if in.To != "" {
		t, err := time.Parse(time.DateOnly, in.To)
		if err != nil {
			return "", "", unprocessable("to is not a date")
		}
		to = t
	}
	from := to.AddDate(0, 0, -6)
	if in.From != "" {
		t, err := time.Parse(time.DateOnly, in.From)
		if err != nil {
			return "", "", unprocessable("from is not a date")
		}
		from = t
	}
	return from.Format(time.DateOnly), to.AddDate(0, 0, 1).Format(time.DateOnly), nil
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
	check := func(ctx context.Context, in *reportIn) (string, string, error) {
		p, err := signedIn(ctx)
		if err != nil {
			return "", "", err
		}
		if err := auth.Require(p, "reports.view"); err != nil {
			return "", "", crud.Err(err)
		}
		if err := d.canSeeChild(p, in.ChildID); err != nil {
			return "", "", crud.Err(err)
		}
		return in.span(d.Now())
	}

	huma.Register(api, huma.Operation{OperationID: "report-usage", Method: http.MethodGet, Path: Prefix + "/reports/usage", Tags: tags, Summary: "A child's screen time by day and app"},
		func(ctx context.Context, in *reportIn) (*struct{ Body UsageReport }, error) {
			from, end, err := check(ctx, in)
			if err != nil {
				return nil, err
			}
			var r UsageReport
			if r.Days, err = query(ctx, d, func(v *DaySeconds) []any { return []any{&v.Day, &v.Seconds} },
				`SELECT day, sum(seconds) FROM usage_daily WHERE child_id = ? AND day >= ? AND day < ? GROUP BY day ORDER BY day`, in.ChildID, from, end); err != nil {
				return nil, err
			}
			if r.Apps, err = query(ctx, d, func(v *AppSeconds) []any { return []any{&v.Package, &v.Seconds} },
				`SELECT package_name, sum(seconds) AS s FROM usage_daily WHERE child_id = ? AND day >= ? AND day < ? GROUP BY package_name ORDER BY s DESC`, in.ChildID, from, end); err != nil {
				return nil, err
			}
			type kind struct {
				K string
				S int64
			}
			kinds, err := query(ctx, d, func(v *kind) []any { return []any{&v.K, &v.S} },
				`SELECT kind, sum(seconds) FROM time_ledger WHERE child_id = ? AND occurred_at >= ? AND occurred_at < ? GROUP BY kind`, in.ChildID, from, end)
			if err != nil {
				return nil, err
			}
			r.Ledger = map[string]int64{}
			for _, k := range kinds {
				r.Ledger[k.K] = k.S
			}
			return &struct{ Body UsageReport }{r}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "report-activity", Method: http.MethodGet, Path: Prefix + "/reports/activity", Tags: tags, Summary: "A child's domains, web pages and calls"},
		func(ctx context.Context, in *reportIn) (*struct{ Body ActivityReport }, error) {
			from, end, err := check(ctx, in)
			if err != nil {
				return nil, err
			}
			var r ActivityReport
			if r.Domains, err = query(ctx, d, func(v *DomainCount) []any { return []any{&v.Domain, &v.Queries, &v.Blocked} },
				`SELECT domain, sum(queries) AS n, sum(blocked) FROM dns_daily WHERE child_id = ? AND day >= ? AND day < ? GROUP BY domain ORDER BY n DESC LIMIT 500`, in.ChildID, from, end); err != nil {
				return nil, err
			}
			if r.Visits, err = query(ctx, d, func(v *Visit) []any { return []any{&v.URL, &v.Host, &v.Browser, &v.At} },
				`SELECT url, host, browser, visited_at FROM web_visit WHERE child_id = ? AND visited_at >= ? AND visited_at < ? ORDER BY visited_at DESC LIMIT 500`, in.ChildID, from, end); err != nil {
				return nil, err
			}
			if r.Calls, err = query(ctx, d, func(v *Call) []any {
				return []any{&v.Number, &v.Direction, &v.StartedAt, &v.Seconds, &v.Emergency}
			}, `SELECT number, direction, started_at, duration_s, emergency FROM call_log WHERE child_id = ? AND started_at >= ? AND started_at < ? ORDER BY started_at DESC LIMIT 500`, in.ChildID, from, end); err != nil {
				return nil, err
			}
			return &struct{ Body ActivityReport }{r}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "report-learning", Method: http.MethodGet, Path: Prefix + "/reports/learning", Tags: tags, Summary: "A child's questions by day and type"},
		func(ctx context.Context, in *reportIn) (*struct{ Body LearningReport }, error) {
			from, end, err := check(ctx, in)
			if err != nil {
				return nil, err
			}
			const counts = `sum(outcome = 'correct'), sum(outcome = 'wrong'), sum(outcome = 'skipped')`
			var r LearningReport
			if r.Days, err = query(ctx, d, func(v *LearningDay) []any {
				return []any{&v.Day, &v.Correct, &v.Wrong, &v.Skipped, &v.CreditedSeconds}
			}, `SELECT substr(answered_at, 1, 10) AS day, `+counts+`, sum(credited_seconds) FROM question_attempt
				WHERE child_id = ? AND answered_at >= ? AND answered_at < ? GROUP BY day ORDER BY day`, in.ChildID, from, end); err != nil {
				return nil, err
			}
			if r.Types, err = query(ctx, d, func(v *LearningType) []any { return []any{&v.Type, &v.Correct, &v.Wrong, &v.Skipped} },
				`SELECT type, `+counts+` FROM question_attempt WHERE child_id = ? AND answered_at >= ? AND answered_at < ? GROUP BY type ORDER BY type`, in.ChildID, from, end); err != nil {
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
	from := now.AddDate(0, 0, -6).Format(time.DateOnly)
	children, err := query(ctx, d, func(v *row) []any { return []any{&v.ID, &v.Name, &v.Seconds, &v.Earned} },
		`SELECT c.id, c.name,
			(SELECT coalesce(sum(seconds), 0) FROM usage_daily WHERE child_id = c.id AND day >= ?),
			(SELECT coalesce(sum(seconds), 0) FROM time_ledger WHERE child_id = c.id AND kind = 'earned' AND occurred_at >= ?)
		FROM child c`, from, from)
	if err != nil {
		return err
	}
	for _, c := range children {
		body := []string{fmt.Sprintf("Screen time: %dh %02dm", c.Seconds/3600, c.Seconds/60%60)}
		if c.Earned > 0 {
			body = append(body, fmt.Sprintf("Earned by learning: %d min", c.Earned/60))
		}
		d.Tell(notify.Message{Event: "summary.weekly", ChildID: c.ID, Title: c.Name + "'s week", Body: strings.Join(body, "\n"), URL: "/reports/usage"})
	}
	return PutSetting(ctx, d.DB, "summary.week", "", week, now)
}
