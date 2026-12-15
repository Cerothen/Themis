package rules

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// DomainRules are the DNS filter's block and allow lists for every child or one child.
type DomainRules struct {
	Blocked []string `json:"blocked" maxItems:"5000" doc:"Domains blocked with their subdomains"`
	Allowed []string `json:"allowed" maxItems:"5000" doc:"Domains always allowed with their subdomains; wins over blocked"`
}

var domainRe = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)

// CleanDomain turns what a parent typed ("https://www.Example.com/x", "*.example.com") into a
// domain, or "" when it isn't one.
func CleanDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+3:]
	}
	if i := strings.IndexAny(d, "/?#:"); i >= 0 {
		d = d[:i]
	}
	d = strings.TrimPrefix(d, "*.")
	d = strings.Trim(d, ".")
	if len(d) > 253 || !domainRe.MatchString(d) {
		return ""
	}
	return d
}

func cleanDomains(list []string) []string {
	out := []string{}
	for _, d := range list {
		if d = CleanDomain(d); d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// DomainRulesFor returns the lists for childID ("" = every child).
func (s *Service) DomainRulesFor(ctx context.Context, childID string) (*DomainRules, error) {
	out := &DomainRules{Blocked: []string{}, Allowed: []string{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT domain, action FROM domain_rule WHERE child_id IS ? ORDER BY domain`, nullable(childID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d, a string
		if err := rows.Scan(&d, &a); err != nil {
			return nil, err
		}
		if a == "allow" {
			out.Allowed = append(out.Allowed, d)
		} else {
			out.Blocked = append(out.Blocked, d)
		}
	}
	return out, rows.Err()
}

// SetDomainRules replaces the lists for childID. A domain in both lists is allowed.
func (s *Service) SetDomainRules(ctx context.Context, childID string, r DomainRules) error {
	allowed := cleanDomains(r.Allowed)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM domain_rule WHERE child_id IS ?`, nullable(childID)); err != nil {
		return err
	}
	for _, d := range allowed {
		if _, err := tx.ExecContext(ctx, `INSERT INTO domain_rule (child_id, domain, action) VALUES (?, ?, 'allow')`, nullable(childID), d); err != nil {
			return err
		}
	}
	for _, d := range cleanDomains(r.Blocked) {
		if slices.Contains(allowed, d) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO domain_rule (child_id, domain, action) VALUES (?, ?, 'block')`, nullable(childID), d); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

// DeviceNetwork is a device's network settings.
type DeviceNetwork struct {
	DNSFilter bool `json:"dnsFilter" doc:"Run the on-device DNS filter (a local VPN): logs looked-up domains and applies domain rules"`
	Lockdown  bool `json:"lockdown" doc:"Device Owner: always-on with lockdown, so no traffic leaves while the VPN is down"`
	WireGuard bool `json:"wireguard" required:"false" doc:"Run the WireGuard tunnel instead of the DNS filter (Android runs one VPN at a time)"`
	// WireGuardConfig is wg-quick text. Returned only to admins; empty in a PUT keeps the stored one.
	WireGuardConfig string `json:"wireguardConfig,omitempty" maxLength:"16384" doc:"wg-quick configuration ([Interface] and [Peer] sections). Admins only; omit to keep the stored one"`
	HasWireGuard    bool   `json:"hasWireguardConfig" required:"false" readOnly:"true" doc:"A tunnel configuration is stored"`
	Inherited       bool   `json:"inherited,omitempty" required:"false" readOnly:"true" doc:"The device has no settings of its own: these are everyone's"`
}

// ErrNetwork reports settings that can't be applied together.
var ErrNetwork = errors.New("network")

// Network returns a device's settings (all off when never set), with the tunnel configuration
// when withSecret is set.
func (s *Service) Network(ctx context.Context, deviceID string, withSecret bool) (*DeviceNetwork, error) {
	n := &DeviceNetwork{}
	var sealed []byte
	err := s.DB.QueryRowContext(ctx, `SELECT dns_filter, lockdown, wireguard, wireguard_sealed FROM device_network WHERE device_id = ?`, deviceID).
		Scan(&n.DNSFilter, &n.Lockdown, &n.WireGuard, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		g, err := s.GlobalNetwork(ctx)
		if err != nil {
			return nil, err
		}
		return &DeviceNetwork{DNSFilter: g.DNSFilter, Lockdown: g.Lockdown, Inherited: true}, nil
	}
	if err != nil {
		return nil, err
	}
	n.HasWireGuard = len(sealed) > 0
	if withSecret && n.HasWireGuard {
		plain, err := s.open(sealed)
		if err != nil {
			return nil, err
		}
		n.WireGuardConfig = string(plain)
	}
	return n, nil
}

// SetNetwork stores a device's settings and bumps the rules revision so the device picks them up.
func (s *Service) SetNetwork(ctx context.Context, deviceID string, n DeviceNetwork) error {
	if n.DNSFilter && n.WireGuard {
		return fmt.Errorf("%w: the DNS filter and a WireGuard tunnel can't run together (Android allows one VPN)", ErrNetwork)
	}
	cur, err := s.Network(ctx, deviceID, false)
	if err != nil {
		return err
	}
	var sealed any
	if cfg := strings.TrimSpace(n.WireGuardConfig); cfg != "" {
		if err := checkWireGuard(cfg); err != nil {
			return err
		}
		sealed = s.seal([]byte(cfg + "\n"))
	} else if n.WireGuard && !cur.HasWireGuard {
		return fmt.Errorf("%w: paste a WireGuard configuration first", ErrNetwork)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO device_network (device_id, dns_filter, lockdown, wireguard, wireguard_sealed) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET dns_filter = excluded.dns_filter, lockdown = excluded.lockdown, wireguard = excluded.wireguard,
		wireguard_sealed = coalesce(excluded.wireguard_sealed, wireguard_sealed)`, deviceID, n.DNSFilter, n.Lockdown, n.WireGuard, sealed); err != nil {
		return err
	}
	return s.bump(ctx)
}

// checkWireGuard does a light check of wg-quick text; the device's WireGuard library parses it fully.
func checkWireGuard(cfg string) error {
	lower := strings.ToLower(cfg)
	for _, need := range []string{"[interface]", "privatekey", "[peer]", "publickey", "endpoint"} {
		if !strings.Contains(lower, need) {
			return fmt.Errorf("%w: the WireGuard configuration has no %s", ErrNetwork, need)
		}
	}
	return nil
}

// DNSDay is one domain's lookups for a child on a local day, as a device reports it.
type DNSDay struct {
	Day     string `json:"day" pattern:"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"`
	ChildID string `json:"child_id"`
	Domain  string `json:"domain" minLength:"1" maxLength:"253"`
	Queries int64  `json:"queries" minimum:"0"`
	Blocked int64  `json:"blocked" minimum:"0"`
	App     string `json:"app,omitempty" maxLength:"255" doc:"Package name of the app that looked it up; empty when the device could not tell (before Android 10)"`
}

// SetDNS stores day totals from a device. Totals only grow.
func (s *Service) SetDNS(ctx context.Context, deviceID string, list []DNSDay) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range list {
		dom := CleanDomain(d.Domain)
		if dom == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO dns_daily (device_id, child_id, day, domain, app, queries, blocked)
			SELECT ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?)
			ON CONFLICT (device_id, child_id, day, domain, app) DO UPDATE SET queries = max(queries, excluded.queries), blocked = max(blocked, excluded.blocked)`,
			deviceID, d.ChildID, d.Day, dom, strings.TrimSpace(d.App), d.Queries, d.Blocked, d.ChildID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DomainTotal is one domain's lookups by one app for one child over a report's period.
type DomainTotal struct {
	ChildID  string `json:"childId"`
	Domain   string `json:"domain"`
	App      string `json:"app" doc:"Package name of the app that looked it up; empty when unknown"`
	AppLabel string `json:"appLabel" doc:"The app's name as last reported by a device, or empty"`
	Queries  int64  `json:"queries"`
	Blocked  int64  `json:"blocked"`
	Days     int    `json:"days" doc:"Days it was looked up on"`
	LastDay  string `json:"lastDay"`
}

// DomainQuery narrows the domain report.
type DomainQuery struct {
	From        string // first local day
	Q           string // substring of the domain
	BlockedOnly bool   // only domains with blocked lookups
	ShowHidden  bool   // include domains matching a hidden pattern
	Limit       int
}

// hiddenClause is true for a domain matching a dns_hidden pattern; `*.x` also matches x.
const hiddenClause = `EXISTS (SELECT 1 FROM dns_hidden h WHERE d.domain GLOB h.pattern
	OR (substr(h.pattern, 1, 2) = '*.' AND d.domain = substr(h.pattern, 3)))`

// Domains reports looked-up domains per app from the given local day on, most looked-up first.
func (s *Service) Domains(ctx context.Context, kids Kids, q DomainQuery) ([]DomainTotal, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.child_id, d.domain, d.app, ifnull(a.label, ''), sum(d.queries), sum(d.blocked), count(DISTINCT d.day), max(d.day)
		FROM dns_daily d LEFT JOIN app a ON a.package_name = d.app
		WHERE d.day >= ? AND (? IS NULL OR d.child_id IN (SELECT value FROM json_each(?))) AND instr(d.domain, ?) > 0
		AND (? = 1 OR NOT `+hiddenClause+`)
		GROUP BY d.child_id, d.domain, d.app HAVING (? = 0 OR sum(d.blocked) > 0) ORDER BY sum(d.queries) DESC, d.domain, d.app LIMIT ?`,
		q.From, kids.arg(), kids.arg(), strings.ToLower(q.Q), q.ShowHidden, q.BlockedOnly, q.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DomainTotal{}
	for rows.Next() {
		var t DomainTotal
		if err := rows.Scan(&t.ChildID, &t.Domain, &t.App, &t.AppLabel, &t.Queries, &t.Blocked, &t.Days, &t.LastDay); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// HiddenDomains are the patterns left out of the domain report.
type HiddenDomains struct {
	Patterns []string `json:"patterns" maxItems:"500" doc:"Domains to leave out of the report. * matches anything; *.example.com also covers example.com."`
}

// CleanPattern lower-cases a hidden-domain pattern and keeps only letters, digits, '.', '-' and '*'.
func CleanPattern(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	if i := strings.Index(p, "://"); i >= 0 {
		p = p[i+3:]
	}
	if i := strings.IndexAny(p, "/:"); i >= 0 {
		p = p[:i]
	}
	var b strings.Builder
	for _, r := range p {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '*' || r == '_' {
			b.WriteRune(r)
		}
	}
	p = strings.Trim(b.String(), ".")
	if strings.Trim(p, "*.") == "" {
		return "" // "*" alone would hide everything
	}
	return p
}

// HiddenDomainPatterns lists the hidden patterns, sorted.
func (s *Service) HiddenDomainPatterns(ctx context.Context) (*HiddenDomains, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT pattern FROM dns_hidden ORDER BY pattern`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &HiddenDomains{Patterns: []string{}}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out.Patterns = append(out.Patterns, p)
	}
	return out, rows.Err()
}

// SetHiddenDomainPatterns replaces the hidden patterns; invalid ones are dropped.
func (s *Service) SetHiddenDomainPatterns(ctx context.Context, h HiddenDomains) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM dns_hidden`); err != nil {
		return err
	}
	for _, p := range h.Patterns {
		if p = CleanPattern(p); p != "" {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO dns_hidden (pattern) VALUES (?)`, p); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// PruneDNS deletes day totals older than the retention period.
func (s *Service) PruneDNS(ctx context.Context, retention time.Duration) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM dns_daily WHERE day < ?`, time.Now().Add(-retention).Format("2006-01-02"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
