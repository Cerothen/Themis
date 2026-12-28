package v1

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/agents"
	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/backup"
	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/version"
)

const backupKey = "backups"

// BackupSettings are the scheduled backup options.
type BackupSettings struct {
	Enabled      bool   `json:"enabled"`
	Frequency    string `json:"frequency" enum:"daily,weekly"`
	Keep         int    `json:"keep" minimum:"0" maximum:"365" doc:"Files kept; 0 keeps all"`
	IncludeMedia bool   `json:"includeMedia" doc:"Also back up screenshots and file transfers"`
}

type storedBackupSettings struct {
	BackupSettings
	Passphrase []byte `json:"passphrase,omitempty"` // sealed
}

// BackupRun is one backup attempt.
type BackupRun struct {
	ID         string  `json:"id"`
	StartedAt  string  `json:"startedAt"`
	FinishedAt *string `json:"finishedAt,omitempty"`
	Scheduled  bool    `json:"scheduled"`
	OK         bool    `json:"ok"`
	File       string  `json:"file,omitempty"`
	Size       int64   `json:"size"`
	Error      string  `json:"error,omitempty"`
}

// Backups is Settings > Server > Backups.
type Backups struct {
	Settings      BackupSettings `json:"settings"`
	HasPassphrase bool           `json:"hasPassphrase"`
	Overdue       bool           `json:"overdue" doc:"No good backup within twice the interval"`
	Runs          []BackupRun    `json:"runs"`
}

// Health is Settings > Server > Health.
type Health struct {
	Version       string `json:"version"`
	StartedAt     string `json:"startedAt"`
	DatabaseBytes int64  `json:"databaseBytes"`
	DataBytes     int64  `json:"dataBytes"`
	MaxBytes      int64  `json:"maxBytes" doc:"Storage cap for screenshots and transfers; 0 none"`
	MediaBytes    int64  `json:"mediaBytes"`
	Children      int    `json:"children"`
	Devices       int    `json:"devices"`
	DevicesOnline int    `json:"devicesOnline"`
	LastBackupAt  string `json:"lastBackupAt,omitempty"`
	BackupOverdue bool   `json:"backupOverdue"`
}

var started = time.Now()

func interval(freq string) time.Duration {
	if freq == "weekly" {
		return 7 * 24 * time.Hour
	}
	return 24 * time.Hour
}

func (d *Deps) backupSettings(ctx context.Context) (storedBackupSettings, error) {
	s := storedBackupSettings{BackupSettings: BackupSettings{Frequency: "daily", Keep: 14}}
	_, err := GetSetting(ctx, d.DB, backupKey, &s)
	return s, err
}

func (d *Deps) lastGoodBackup(ctx context.Context) (string, error) {
	var at string
	err := d.DB.QueryRowContext(ctx, `SELECT coalesce(max(started_at), '') FROM backup_run WHERE ok = 1`).Scan(&at)
	return at, err
}

func (d *Deps) backupOverdue(s storedBackupSettings, last string) bool {
	if !s.Enabled {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, last)
	return err != nil || d.Now().Sub(t) > 2*interval(s.Frequency)
}

// RunBackup writes one backup into the data directory and records it.
func (d *Deps) RunBackup(ctx context.Context, scheduled bool) (BackupRun, error) {
	s, err := d.backupSettings(ctx)
	if err != nil {
		return BackupRun{}, err
	}
	pass := ""
	if len(s.Passphrase) > 0 {
		b, err := d.Sealer.Open(s.Passphrase)
		if err != nil {
			return BackupRun{}, err
		}
		pass = string(b)
	}
	run := BackupRun{ID: ids.New(), StartedAt: entity.Timestamp(d.Now()), Scheduled: scheduled}
	name, size, werr := backup.WriteFile(ctx, d.DB, d.Cfg.DataDir, pass, s.IncludeMedia, d.Now())
	run.File, run.Size, run.OK = name, size, werr == nil
	if werr != nil {
		run.Error = werr.Error()
	}
	done := entity.Timestamp(d.Now())
	run.FinishedAt = &done
	if _, err := d.DB.ExecContext(ctx, `INSERT INTO backup_run (id, started_at, finished_at, scheduled, ok, path, size, error) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.StartedAt, done, scheduled, run.OK, run.File, run.Size, run.Error); err != nil {
		return run, err
	}
	if werr == nil {
		if err := backup.Prune(d.Cfg.DataDir, s.Keep); err != nil {
			return run, err
		}
	}
	return run, nil
}

// BackupIfDue runs the scheduled backup when the last attempt is old enough.
func (d *Deps) BackupIfDue(ctx context.Context) error {
	s, err := d.backupSettings(ctx)
	if err != nil || !s.Enabled {
		return err
	}
	var last string
	if err := d.DB.QueryRowContext(ctx, `SELECT coalesce(max(started_at), '') FROM backup_run WHERE scheduled = 1 AND ok = 1`).Scan(&last); err != nil {
		return err
	}
	// The hourly caller drifts, so allow a few minutes early. A failed backup is
	// tried again on the next round.
	if t, err := time.Parse(time.RFC3339Nano, last); err == nil && d.Now().Sub(t) < interval(s.Frequency)-5*time.Minute {
		return nil
	}
	run, err := d.RunBackup(ctx, true)
	if err == nil && !run.OK {
		return errors.New(run.Error)
	}
	return err
}

func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			if i, err := e.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// childTables hold what was collected about a child; export and delete cover them.
var childTables = []string{"time_ledger", "usage_daily", "app_time", "rule_time", "dns_daily", "web_visit", "call_log",
	"custom_game_session", "custom_game_state", "time_request", "app_request", "chore_done", "location_point", "place_event"}

func queryMaps(ctx context.Context, q entity.Querier, query string, args ...any) ([]map[string]any, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, c := range cols {
			m[c] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func exportChild(ctx context.Context, q *sql.DB, id string) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name, query string) error {
		rows, err := queryMaps(ctx, q, query, id)
		if err != nil {
			return err
		}
		w, err := z.Create(name + ".json")
		if err != nil {
			return err
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if err := add("child", `SELECT * FROM child WHERE id = ?`); err != nil {
		return nil, err
	}
	for _, t := range childTables {
		if err := add(t, "SELECT * FROM "+t+" WHERE child_id = ?"); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type fileOut struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

type agentUpload struct {
	File    huma.FormFile `form:"file" required:"true"`
	OS      string        `form:"os" required:"false" enum:"android,ios,windows,macos" doc:"Read from the file when left out"`
	Name    string        `form:"name" required:"false" maxLength:"120"`
	Version string        `form:"version" required:"false" maxLength:"60" doc:"Needed for macOS and iOS; the Android and Windows apps carry theirs"`
}

func agentErr(err error) error {
	switch {
	case errors.Is(err, agents.ErrNotFound):
		return huma.Error404NotFound("not found")
	case errors.Is(err, agents.ErrInvalid):
		return huma.Error422UnprocessableEntity(err.Error())
	}
	return err
}

func registerOps(api huma.API, d *Deps) {
	require := func(ctx context.Context, perm string) (*auth.Principal, error) {
		p, err := signedIn(ctx)
		if err != nil {
			return nil, err
		}
		if err := auth.Require(p, perm); err != nil {
			return nil, crud.Err(err)
		}
		return p, nil
	}

	ag := []string{"Agents"}
	huma.Register(api, huma.Operation{OperationID: "list-agents", Method: http.MethodGet, Path: Prefix + "/agents", Tags: ag, Summary: "Uploaded agent packages"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []agents.Package }, error) {
			if _, err := require(ctx, "devices.view"); err != nil {
				return nil, err
			}
			l, err := d.Agents.List(ctx)
			return &struct{ Body []agents.Package }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "upload-agent", Method: http.MethodPost, Path: Prefix + "/agents", Tags: ag, Summary: "Upload an agent package", DefaultStatus: http.StatusCreated,
		MaxBodyBytes: agents.MaxSize + 1<<20, BodyReadTimeout: -1, Metadata: holding("agents.manage")},
		func(ctx context.Context, in *struct {
			RawBody huma.MultipartFormFiles[agentUpload]
		}) (*struct{ Body *agents.Package }, error) {
			p, err := require(ctx, "agents.manage")
			if err != nil {
				return nil, err
			}
			f := in.RawBody.Data()
			defer f.File.Close()
			pkg, err := d.Agents.Add(ctx, f.OS, f.Name, f.Version, p.UserID, io.Reader(f.File))
			if err != nil {
				return nil, agentErr(err)
			}
			d.Audit(ctx, "agent.uploaded", "agent/"+pkg.ID, map[string]string{"os": pkg.OS, "version": pkg.Version})
			return &struct{ Body *agents.Package }{pkg}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "set-default-agent", Method: http.MethodPut, Path: Prefix + "/agents/{id}/default", Tags: ag, Summary: "Make a package the one /app serves", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if _, err := require(ctx, "agents.manage"); err != nil {
				return nil, err
			}
			if err := d.Agents.SetDefault(ctx, in.ID); err != nil {
				return nil, agentErr(err)
			}
			d.Audit(ctx, "agent.default", "agent/"+in.ID, nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-agent", Method: http.MethodDelete, Path: Prefix + "/agents/{id}", Tags: ag, Summary: "Delete a package", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if _, err := require(ctx, "agents.manage"); err != nil {
				return nil, err
			}
			if err := d.Agents.Delete(ctx, in.ID); err != nil {
				return nil, agentErr(err)
			}
			d.Audit(ctx, "agent.deleted", "agent/"+in.ID, nil)
			return nil, nil
		})

	registerSigning(api, d, require)
	registerAppID(api, d, require)

	srv := []string{"Server"}
	huma.Register(api, huma.Operation{OperationID: "get-backups", Method: http.MethodGet, Path: Prefix + "/backups", Tags: srv, Summary: "Backup schedule, recent runs and every backup that is still there"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body Backups }, error) {
			if _, err := require(ctx, "settings.server"); err != nil {
				return nil, err
			}
			s, err := d.backupSettings(ctx)
			if err != nil {
				return nil, err
			}
			last, err := d.lastGoodBackup(ctx)
			if err != nil {
				return nil, err
			}
			out := Backups{Settings: s.BackupSettings, HasPassphrase: len(s.Passphrase) > 0, Overdue: d.backupOverdue(s, last), Runs: []BackupRun{}}
			rows, err := d.DB.QueryContext(ctx, `SELECT id, started_at, finished_at, scheduled, ok, path, size, error FROM backup_run ORDER BY started_at DESC`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			for rows.Next() {
				var r BackupRun
				if err := rows.Scan(&r.ID, &r.StartedAt, &r.FinishedAt, &r.Scheduled, &r.OK, &r.File, &r.Size, &r.Error); err != nil {
					return nil, err
				}
				if r.File != "" {
					if _, err := os.Stat(filepath.Join(d.Cfg.DataDir, backup.Dir, r.File)); err != nil {
						r.File = "" // pruned
					}
				}
				if r.File == "" && len(out.Runs) >= 50 {
					continue
				}
				out.Runs = append(out.Runs, r)
			}
			return &struct{ Body Backups }{out}, rows.Err()
		})
	huma.Register(api, huma.Operation{OperationID: "update-backup-settings", Method: http.MethodPut, Path: Prefix + "/backups/settings", Tags: srv, Summary: "Change the backup schedule", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			Body struct {
				BackupSettings
				Passphrase *string `json:"passphrase,omitempty" doc:"Left out keeps it; empty removes encryption (administrators)"`
			}
		}) (*struct{}, error) {
			p, err := require(ctx, "settings.server")
			if err != nil {
				return nil, err
			}
			if in.Body.Passphrase != nil && !p.Admin() {
				return nil, huma.Error403Forbidden("only administrators can change the passphrase")
			}
			s, err := d.backupSettings(ctx)
			if err != nil {
				return nil, err
			}
			s.BackupSettings = in.Body.BackupSettings
			if pw := in.Body.Passphrase; pw != nil {
				s.Passphrase = nil
				if *pw != "" {
					s.Passphrase = d.Sealer.Seal([]byte(*pw))
				}
			}
			if err := PutSetting(ctx, d.DB, backupKey, p.UserID, s, d.Now()); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.backups", "settings/backups", in.Body.BackupSettings)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "run-backup", Method: http.MethodPost, Path: Prefix + "/backups/run", Tags: srv, Summary: "Back up now"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body BackupRun }, error) {
			if _, err := require(ctx, "settings.server"); err != nil {
				return nil, err
			}
			run, err := d.RunBackup(ctx, false)
			if err != nil {
				return nil, err
			}
			d.Audit(ctx, "backup.run", "backup/"+run.ID, nil)
			return &struct{ Body BackupRun }{run}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "download-backup", Method: http.MethodGet, Path: Prefix + "/backups/{id}/download", Tags: srv, Summary: "Download a backup file (administrators: it holds every key and password hash of the server)"},
		func(ctx context.Context, in *idPath) (*huma.StreamResponse, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			var name string
			if err := d.DB.QueryRowContext(ctx, `SELECT path FROM backup_run WHERE id = ? AND ok = 1`, in.ID).Scan(&name); err != nil {
				return nil, huma.Error404NotFound("not found")
			}
			f, err := os.Open(filepath.Join(d.Cfg.DataDir, backup.Dir, filepath.Base(name)))
			if err != nil {
				return nil, huma.Error404NotFound("the file is gone")
			}
			d.Audit(ctx, "backup.downloaded", "backup/"+in.ID, nil)
			return &huma.StreamResponse{Body: func(hctx huma.Context) {
				defer f.Close()
				hctx.SetHeader("Content-Type", "application/octet-stream")
				hctx.SetHeader("Content-Disposition", `attachment; filename="`+filepath.Base(name)+`"`)
				_, _ = io.Copy(hctx.BodyWriter(), f)
			}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-backup", Method: http.MethodDelete, Path: Prefix + "/backups/{id}", Tags: srv, Summary: "Delete a backup with its file (administrators)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			var name string
			if err := d.DB.QueryRowContext(ctx, `SELECT path FROM backup_run WHERE id = ?`, in.ID).Scan(&name); errors.Is(err, sql.ErrNoRows) {
				return nil, huma.Error404NotFound("not found")
			} else if err != nil {
				return nil, err
			}
			if name != "" { // a run that failed has no file
				if err := os.Remove(filepath.Join(d.Cfg.DataDir, backup.Dir, filepath.Base(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return nil, err
				}
			}
			if _, err := d.DB.ExecContext(ctx, `DELETE FROM backup_run WHERE id = ?`, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "backup.deleted", "backup/"+in.ID, map[string]string{"file": name})
			return nil, nil
		})

	huma.Register(api, huma.Operation{OperationID: "get-health", Method: http.MethodGet, Path: Prefix + "/health", Tags: srv, Summary: "Server health: storage, devices, backups"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body Health }, error) {
			if _, err := require(ctx, "settings.server"); err != nil {
				return nil, err
			}
			h := Health{Version: version.Version, StartedAt: entity.Timestamp(started), MaxBytes: int64(d.Cfg.Storage.MaxGB) << 30,
				DataBytes: dirSize(d.Cfg.DataDir), MediaBytes: dirSize(filepath.Join(d.Cfg.DataDir, "media"))}
			for _, suffix := range []string{"", "-wal"} {
				if fi, err := os.Stat(filepath.Join(d.Cfg.DataDir, db.FileName+suffix)); err == nil {
					h.DatabaseBytes += fi.Size()
				}
			}
			if err := d.DB.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM child), (SELECT count(*) FROM device WHERE parent_id IS NULL)`).Scan(&h.Children, &h.Devices); err != nil {
				return nil, err
			}
			if d.Hub != nil {
				ids, err := queryMaps(ctx, d.DB, `SELECT id, coalesce(parent_id, id) AS device FROM device`)
				if err != nil {
					return nil, err
				}
				online := map[any]bool{}
				for _, m := range ids {
					if id, _ := m["id"].(string); d.Hub.Online(id) {
						online[m["device"]] = true
					}
				}
				h.DevicesOnline += len(online)
			}
			s, err := d.backupSettings(ctx)
			if err != nil {
				return nil, err
			}
			if h.LastBackupAt, err = d.lastGoodBackup(ctx); err != nil {
				return nil, err
			}
			h.BackupOverdue = d.backupOverdue(s, h.LastBackupAt)
			return &struct{ Body Health }{h}, nil
		})

	ch := []string{"Children"}
	huma.Register(api, huma.Operation{OperationID: "export-child", Method: http.MethodGet, Path: Prefix + "/children/{id}/export", Tags: ch, Summary: "Everything collected about a child, as a ZIP of JSON files"},
		func(ctx context.Context, in *idPath) (*fileOut, error) {
			if err := d.mayChild(auth.FromContext(ctx), "children.edit", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			b, err := exportChild(ctx, d.DB, in.ID)
			if err != nil {
				return nil, err
			}
			d.Audit(ctx, "child.exported", "child/"+in.ID, nil)
			return &fileOut{ContentType: "application/zip", ContentDisposition: `attachment; filename="child-data.zip"`, Body: b}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-child-data", Method: http.MethodDelete, Path: Prefix + "/children/{id}/data", Tags: ch, Summary: "Delete everything collected about a child (the child and settings stay)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if err := d.mayChild(auth.FromContext(ctx), "children.edit", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			for _, t := range childTables {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+t+" WHERE child_id = ?", in.ID); err != nil {
					return nil, err
				}
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			d.Audit(ctx, "child.data_deleted", "child/"+in.ID, nil)
			return nil, nil
		})
}
