package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/backup"
	"github.com/Cerothen/themis/server/internal/ids"
)

// AuditRetention is how long the activity log is kept.
const AuditRetention = 365 * 24 * time.Hour

type auditedKey struct{}

// audit records a guardian's action. Handlers call it for actions with a more specific name
// than their operation; every other change is recorded by auditMiddleware.
func (s *Server) audit(ctx context.Context, action, target string) {
	if done, ok := ctx.Value(auditedKey{}).(*bool); ok {
		*done = true
	}
	if p := auth.FromContext(ctx); p != nil {
		_, _ = s.d.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target) VALUES (?, 'guardian', ?, ?, ?)`,
			ids.New(), p.GuardianID, action, target)
	}
}

// Changes not worth a line in the activity log.
var auditSkip = map[string]bool{"login": true, "logout": true, "post-setup": true, "add-push-subscription": true, "remove-push-subscription": true}

// auditMiddleware logs every successful change a signed-in guardian makes, named by its
// operation id and the {id} in its path, unless the handler logged it itself.
func (s *Server) auditMiddleware(ctx huma.Context, next func(huma.Context)) {
	op := ctx.Operation()
	if s.d.DB == nil || op == nil || ctx.Method() == http.MethodGet || auditSkip[op.OperationID] ||
		!strings.HasPrefix(op.Path, "/api/v1/") || auth.FromContext(ctx.Context()) == nil {
		next(ctx)
		return
	}
	done := false
	ctx = huma.WithValue(ctx, auditedKey{}, &done)
	next(ctx)
	if st := ctx.Status(); !done && st >= 200 && st < 400 {
		s.audit(context.WithoutCancel(ctx.Context()), op.OperationID, ctx.Param("id"))
	}
}

// AuditEntry is one line of the activity log.
type AuditEntry struct {
	ID         string          `json:"id"`
	At         string          `json:"at" format:"date-time"`
	ActorKind  string          `json:"actorKind" enum:"guardian,device"`
	ActorID    string          `json:"actorId"`
	ActorName  string          `json:"actorName" doc:"Guardian or tablet name; empty once it is deleted"`
	Action     string          `json:"action" doc:"Operation id (for example update-child) or a specific name (for example device.command.lock)"`
	Target     string          `json:"target,omitempty"`
	TargetName string          `json:"targetName,omitempty" doc:"Name of the child, tablet, guardian or schedule the target id names, when it still exists"`
	Details    json.RawMessage `json:"details"`
}

func (s *Server) registerAudit(a huma.API) {
	huma.Register(a, secured(huma.Operation{OperationID: "list-audit", Method: http.MethodGet, Path: "/api/v1/audit",
		Summary: "Activity log", Description: "Changes guardians made and alerts tablets raised, newest first. Kept for a year. Page with before (the last entry's at).",
		Tags: []string{"Audit"}}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			Before string `query:"before" doc:"Only entries older than this time"`
			Limit  int    `query:"limit" minimum:"1" maximum:"500" default:"100"`
			Q      string `query:"q" maxLength:"100" doc:"Only entries whose action, actor or target contains this text"`
		}) (*struct {
			Body struct {
				Items []AuditEntry `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			before := in.Before
			if before == "" {
				before = "9999"
			}
			like := "%" + strings.ToLower(in.Q) + "%"
			rows, err := s.d.DB.QueryContext(ctx, `SELECT l.id, l.at, l.actor_kind, l.actor_id,
				coalesce(g.display_name, d.name, ''), l.action, l.target,
				coalesce((SELECT name FROM child WHERE id = l.target), (SELECT name FROM device WHERE id = l.target),
					(SELECT display_name FROM guardian WHERE id = l.target), (SELECT name FROM schedule WHERE id = l.target), ''),
				l.details_json
				FROM audit_log l
				LEFT JOIN guardian g ON l.actor_kind = 'guardian' AND g.id = l.actor_id
				LEFT JOIN device d ON l.actor_kind = 'device' AND d.id = l.actor_id
				WHERE l.at < ? AND (? = '%%' OR lower(l.action || ' ' || coalesce(g.display_name, d.name, '') || ' ' || l.target) LIKE ?)
				ORDER BY l.at DESC, l.id DESC LIMIT ?`, before, like, like, in.Limit)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := &struct {
				Body struct {
					Items []AuditEntry `json:"items"`
				}
			}{}
			out.Body.Items = []AuditEntry{}
			for rows.Next() {
				var e AuditEntry
				var details string
				if err := rows.Scan(&e.ID, &e.At, &e.ActorKind, &e.ActorID, &e.ActorName, &e.Action, &e.Target, &e.TargetName, &details); err != nil {
					return nil, err
				}
				e.Details = json.RawMessage(details)
				out.Body.Items = append(out.Body.Items, e)
			}
			return out, rows.Err()
		})
}

func (s *Server) registerBackup(a huma.API) {
	huma.Register(a, secured(huma.Operation{OperationID: "download-backup", Method: http.MethodGet, Path: "/api/v1/system/backup",
		Summary: "Download a backup", Description: "A .tar.gz of the data directory with a consistent copy of the database. It holds the server's secret key, so keep it safe. " +
			"Screenshots only with media=true. Restore with `themis restore <archive>` while the server is stopped.",
		Tags:      []string{"System"},
		Responses: map[string]*huma.Response{"200": {Description: "The archive", Content: map[string]*huma.MediaType{"application/gzip": {}}}},
	}, auth.RoleAdmin), func(ctx context.Context, in *struct {
		Media bool `query:"media" doc:"Include screenshots"`
	}) (*huma.StreamResponse, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		s.audit(ctx, "system.backup", "")
		name := "themis-backup-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", "application/gzip")
			hc.SetHeader("Content-Disposition", `attachment; filename="`+name+`"`)
			if err := backup.Write(ctx, s.d.DB, s.d.DataDir, hc.BodyWriter(), in.Media); err != nil {
				slog.Warn("backup", "err", err)
			}
		}}, nil
	})
}
