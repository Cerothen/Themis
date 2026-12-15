package rules

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// WebVisit is one page a device saw open in a browser (snake_case like the bundle).
type WebVisit struct {
	ChildID   string `json:"child_id"`
	DeviceSeq int64  `json:"device_seq"`
	URL       string `json:"url" minLength:"1" maxLength:"2000"`
	Browser   string `json:"browser,omitempty" maxLength:"255" doc:"Package name of the browser"`
	VisitedAt string `json:"visited_at" format:"date-time"`
}

// hostOf returns the lower-case host of an address bar URL, or "" if it has none.
func hostOf(raw string) string {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// AddWebVisits stores visits from a device, ignoring repeats (same device_seq), visits without
// a host and children that no longer exist.
func (s *Service) AddWebVisits(ctx context.Context, deviceID string, list []WebVisit) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, v := range list {
		t, err := time.Parse(time.RFC3339Nano, v.VisitedAt)
		if err != nil {
			return invalid("visited_at %q", v.VisitedAt)
		}
		host := hostOf(v.URL)
		if host == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO web_visit (id, child_id, device_id, device_seq, url, host, browser, visited_at)
			SELECT ?, ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?)
			ON CONFLICT (device_id, device_seq) DO NOTHING`,
			ids.New(), v.ChildID, deviceID, v.DeviceSeq, v.URL, host, v.Browser, t.UTC().Format("2006-01-02T15:04:05.000Z"), v.ChildID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// WebVisitView is one visit in the guardian API.
type WebVisitView struct {
	ID        string `json:"id"`
	ChildID   string `json:"childId"`
	DeviceID  string `json:"deviceId,omitempty"`
	URL       string `json:"url"`
	Host      string `json:"host"`
	Browser   string `json:"browser"`
	VisitedAt string `json:"visitedAt"`
}

// WebHost is how often a child's browsers showed one site.
type WebHost struct {
	Host   string `json:"host"`
	Visits int    `json:"visits"`
	Last   string `json:"last"`
}

// WebHistory has the latest visits and the most visited sites.
type WebHistory struct {
	Visits []WebVisitView `json:"visits"`
	Hosts  []WebHost      `json:"hosts"`
}

// WebHistory lists visits since the given time, newest first; childID and host empty mean all.
func (s *Service) WebHistory(ctx context.Context, kids Kids, host string, since time.Time, limit int) (*WebHistory, error) {
	out := &WebHistory{Visits: []WebVisitView{}, Hosts: []WebHost{}}
	from := since.UTC().Format("2006-01-02T15:04:05.000Z")
	rows, err := s.DB.QueryContext(ctx, `SELECT id, child_id, coalesce(device_id, ''), url, host, browser, visited_at FROM web_visit
		WHERE visited_at >= ? AND (? IS NULL OR child_id IN (SELECT value FROM json_each(?))) AND (? = '' OR host = ?) ORDER BY visited_at DESC LIMIT ?`,
		from, kids.arg(), kids.arg(), host, host, limit)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var v WebVisitView
		if err := rows.Scan(&v.ID, &v.ChildID, &v.DeviceID, &v.URL, &v.Host, &v.Browser, &v.VisitedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out.Visits = append(out.Visits, v)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT host, count(*) AS n, max(visited_at) FROM web_visit
		WHERE visited_at >= ? AND (? IS NULL OR child_id IN (SELECT value FROM json_each(?))) GROUP BY host ORDER BY n DESC, host LIMIT 25`, from, kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h WebHost
		if err := rows.Scan(&h.Host, &h.Visits, &h.Last); err != nil {
			return nil, err
		}
		out.Hosts = append(out.Hosts, h)
	}
	return out, rows.Err()
}

// PruneWebVisits deletes visits older than the retention period.
func (s *Service) PruneWebVisits(ctx context.Context, retention time.Duration) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM web_visit WHERE visited_at < ?`,
		time.Now().Add(-retention).UTC().Format("2006-01-02T15:04:05.000Z"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
