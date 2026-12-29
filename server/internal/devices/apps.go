package devices

import (
	"context"
)

// defaultAgent is the id the Android app is built with (themisApplicationId). Servers give it one of
// their own (package appid).
const defaultAgent = "io.github.cerothen.themis"

// isOwn is the condition that an app id is the app that manages a device: the Android app, built in,
// from this server, or under the name that this very device reports (what one says about itself
// must not protect an app on others), and on Windows its program, its folder (older versions list that) or its entry
// under Installed apps (names: agents/windows/win/brand.go).
func isOwn(id, device string) string {
	return `(` + id + ` IN (SELECT '` + defaultAgent + `' UNION SELECT package_name FROM agent_package WHERE package_name <> ''
		UNION SELECT x.package_name FROM device x JOIN device y ON y.id = ` + device + ` WHERE x.package_name <> '' AND (x.id IN (y.id, y.parent_id) OR x.parent_id = y.id))
		OR lower(` + id + `) IN ('themis', 'themis-agent.exe', 'themisagent') OR ` + id + ` LIKE '%\themis\*' OR ` + id + ` LIKE '%\themis-agent.exe' OR ` + id + ` LIKE '%\themisagent')`
}

// PartOfSystem is the condition that the app of a row (u.package_name, with its app row a) belongs
// to the system and isn't something a child chose to use: the home screen, the settings, and
// preinstalled apps that have no icon on any device. Preinstalled alone isn't enough, since that
// includes the browser and video apps many devices come with.
const PartOfSystem = `(u.package_name IN ('com.android.settings', 'com.google.android.launcher', 'com.microsoft.launcher', 'com.teslacoilsw.launcher', 'app.lawnchair',
		'explorer.exe', 'windows.immersivecontrolpanel_cw5n1h2txyewy')
	OR (coalesce(a.is_system, 0) AND EXISTS (SELECT 1 FROM device_app x WHERE x.package_name = u.package_name)
		AND NOT EXISTS (SELECT 1 FROM device_app x WHERE x.package_name = u.package_name AND x.launchable)))`

// InstalledApp is one app a device reports.
type InstalledApp struct {
	Package    string `json:"package" minLength:"1" maxLength:"255"`
	Label      string `json:"label" maxLength:"200"`
	Version    string `json:"version,omitempty" maxLength:"100"`
	System     bool   `json:"system,omitempty" doc:"Preinstalled by the manufacturer"`
	Launchable bool   `json:"launchable" doc:"Has a launcher icon, so a child can open it"`
	Own        bool   `json:"own,omitempty" readOnly:"true" doc:"The app that manages the device, which can't be suspended or uninstalled; 'offboard' ends its control"`
	Category   string `json:"category,omitempty" enum:"game,audio,video,image,social,news,maps,productivity,accessibility" doc:"What kind of app its maker says it is, where the system tells (Android)"`
	Wakes      bool   `json:"wakes,omitempty" doc:"The push app through which the server wakes the device, which can't be suspended"`
	Home       bool   `json:"home,omitempty" doc:"Can be the device's home screen (a launcher)"`
	State      string `json:"state,omitempty" enum:"suspended,blocked,disabled" doc:"Why it doesn't open there: a parent suspended it, the rules block it now, or it is switched off on the device"`
}

// CatalogApp is an app seen on any device, for pickers.
type CatalogApp struct {
	Package string `json:"package"`
	Label   string `json:"label"`
	System  bool   `json:"system"`
	Devices int    `json:"devices" doc:"How many devices have it installed"`
	Home    bool   `json:"home,omitempty" doc:"Can be the home screen of a device that has it"`
	// Stored and StoredVersion are about the active copy among the app files.
	Stored        bool   `json:"stored,omitempty" doc:"Its installer is on this server"`
	StoredVersion string `json:"storedVersion,omitempty" doc:"The version of the active copy on this server"`
}

// SetApps replaces a device's installed-app list and updates the catalogue.
func (s *Service) SetApps(ctx context.Context, deviceID string, apps []InstalledApp) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM device_app WHERE device_id = ?`, deviceID); err != nil {
		return err
	}
	now := ts(s.now())
	for _, a := range apps {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app (package_name, label, is_system, category, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (package_name) DO UPDATE SET label = CASE WHEN excluded.label <> '' THEN excluded.label ELSE app.label END,
			is_system = excluded.is_system, category = excluded.category, updated_at = excluded.updated_at`, a.Package, a.Label, a.System, a.Category, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO device_app (device_id, package_name, version, launchable, state, wakes, home) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			deviceID, a.Package, a.Version, a.Launchable, a.State, a.Wakes, a.Home); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Apps lists what a device has installed, launchable apps first.
func (s *Service) Apps(ctx context.Context, deviceID string) ([]InstalledApp, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.package_name, a.label, d.version, a.is_system, a.category, d.launchable, d.state, d.wakes, d.home, `+isOwn("d.package_name", "d.device_id")+`
		FROM device_app d JOIN app a ON a.package_name = d.package_name
		WHERE d.device_id = ? ORDER BY d.launchable DESC, lower(a.label), d.package_name`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InstalledApp{}
	for rows.Next() {
		var a InstalledApp
		if err := rows.Scan(&a.Package, &a.Label, &a.Version, &a.System, &a.Category, &a.Launchable, &a.State, &a.Wakes, &a.Home, &a.Own); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// IsOwnApp reports whether pkg is the app that manages a device.
func (s *Service) IsOwnApp(ctx context.Context, deviceID, pkg string) (own bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT `+isOwn("?1", "?2"), pkg, deviceID).Scan(&own)
	return own, err
}

// WakesDevice reports whether a device, in any of its accounts, is woken through the app pkg.
func (s *Service) WakesDevice(ctx context.Context, deviceID, pkg string) (wakes bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM device_app WHERE device_id IN `+family+` AND package_name = ?2 AND wakes)`, deviceID, pkg).Scan(&wakes)
	return wakes, err
}

// Catalog lists every app seen on any device or kept in the software library, or only those for one operating system.
func (s *Service) Catalog(ctx context.Context, os string) ([]CatalogApp, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH lib AS (SELECT package_name, name, source, version FROM app_file WHERE is_active = 1 AND package_name <> '' AND (?1 = '' OR os = ?1))
		SELECT * FROM (
			SELECT a.package_name AS id, a.label AS label, a.is_system, count(d.device_id), coalesce(max(d.home), 0),
				coalesce((SELECT max(source = 'file') FROM lib WHERE lower(lib.package_name) = lower(a.package_name)), 0),
				coalesce((SELECT max(version) FROM lib WHERE lower(lib.package_name) = lower(a.package_name)), '')
			FROM app a LEFT JOIN device_app d ON d.package_name = a.package_name
			WHERE ?1 = '' OR d.device_id IN (SELECT id FROM device WHERE os = ?1)
			GROUP BY a.package_name
			UNION ALL
			SELECT package_name, name, 0, 0, 0, source = 'file', version FROM lib WHERE NOT EXISTS (SELECT 1 FROM app a JOIN device_app d ON d.package_name = a.package_name
				WHERE lower(a.package_name) = lower(lib.package_name) AND (?1 = '' OR d.device_id IN (SELECT id FROM device WHERE os = ?1)))
				AND (?1 <> '' OR NOT EXISTS (SELECT 1 FROM app a WHERE lower(a.package_name) = lower(lib.package_name)))
		) ORDER BY lower(label), id`, os)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogApp{}
	for rows.Next() {
		var a CatalogApp
		if err := rows.Scan(&a.Package, &a.Label, &a.System, &a.Devices, &a.Home, &a.Stored, &a.StoredVersion); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
