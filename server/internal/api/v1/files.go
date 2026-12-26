package v1

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
)

// TransferTTL is how long a transferred file stays on the server.
const TransferTTL = 24 * time.Hour

// Needs names, in an operation's Metadata, the permission that is checked before the request's
// body is read.
const Needs = "needs"

func holding(perm string) map[string]any { return map[string]any{Needs: perm} }

// Transfer is one file moving between a device and a parent.
type Transfer struct {
	ID        string `json:"id"`
	DeviceID  string `json:"deviceId"`
	Direction string `json:"direction" enum:"download,upload" doc:"download: from the device; upload: to it"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Received  int64  `json:"received"`
	SHA256    string `json:"sha256"`
	Status    string `json:"status" enum:"pending,transferring,done,failed,expired"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

// TransferCols and ScanTransfer read a file_transfer row.
const TransferCols = `id, device_id, direction, path, size, received, sha256, status, error, created_at, expires_at`

// ScanTransfer matches TransferCols.
func ScanTransfer(t *Transfer) []any {
	return []any{&t.ID, &t.DeviceID, &t.Direction, &t.Path, &t.Size, &t.Received, &t.SHA256, &t.Status, &t.Error, &t.CreatedAt, &t.ExpiresAt}
}

// TransferFile is where a transfer's bytes are kept.
func (d *Deps) TransferFile(id string) string {
	return filepath.Join(d.Cfg.DataDir, "media", "transfers", id)
}

// ExpireTransfers removes files past their 24 hours, and files without a row.
func (d *Deps) ExpireTransfers(ctx context.Context) error {
	if _, err := d.DB.ExecContext(ctx, `UPDATE file_transfer SET status = 'expired' WHERE expires_at < ? AND status <> 'expired'`, entity.Timestamp(d.Now())); err != nil {
		return err
	}
	entries, _ := os.ReadDir(filepath.Join(d.Cfg.DataDir, "media", "transfers"))
	for _, e := range entries {
		// An upload is written before it gets its row, so young files stay.
		if fi, err := e.Info(); err != nil || d.Now().Sub(fi.ModTime()) < time.Hour {
			continue
		}
		var one int
		err := d.DB.QueryRowContext(ctx, `SELECT 1 FROM file_transfer WHERE id = ? AND status <> 'expired'`, e.Name()).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			os.Remove(d.TransferFile(e.Name()))
		}
	}
	return nil
}

// drive is how a path on Windows starts: C:/Users, or /C:/Users as in a web address.
var drive = regexp.MustCompile(`^/?[A-Za-z]:(/|$)`)

// cleanPath accepts absolute device paths without traversal.
func cleanPath(p string) (string, error) {
	rest := p
	if d := drive.FindString(p); d != "" {
		rest = "/" + p[len(d):]
	}
	if !strings.HasPrefix(rest, "/") || len(p) > 1000 || path.Clean(rest) != rest || strings.ContainsRune(p, 0) {
		return "", unprocessable("give a full path such as /storage/emulated/0/Download/file.txt")
	}
	return p, nil
}

type fileUpload struct {
	File huma.FormFile `form:"file" required:"true"`
	Path string        `form:"path" required:"true" doc:"Full path of the file to create on the device"`
}

func registerFiles(api huma.API, d *Deps) {
	tags := []string{"Files"}
	allowed := func(ctx context.Context, perm, deviceID string) (*auth.Principal, error) {
		p := auth.FromContext(ctx)
		if err := d.mayDevice(ctx, p, perm, deviceID); err != nil {
			return nil, crud.Err(err)
		}
		return p, nil
	}
	maxBytes := func() int64 { return int64(d.Cfg.Transfers.MaxMB) << 20 }
	get := func(ctx context.Context, id string) (Transfer, error) {
		var t Transfer
		err := d.DB.QueryRowContext(ctx, `SELECT `+TransferCols+` FROM file_transfer WHERE id = ?`, id).Scan(ScanTransfer(&t)...)
		if errors.Is(err, sql.ErrNoRows) {
			return t, huma.Error404NotFound("not found")
		}
		return t, err
	}
	// start records a transfer and tells the device about it.
	start := func(ctx context.Context, p *auth.Principal, t Transfer) (Transfer, error) {
		kind := map[string]string{"download": "file_get", "upload": "file_put"}[t.Direction]
		var err error
		if t.DeviceID, err = d.target(ctx, t.DeviceID, kind, nil); err != nil {
			return t, err
		}
		now := d.Now()
		if _, err := d.DB.ExecContext(ctx, `INSERT INTO file_transfer (id, device_id, direction, path, size, sha256, requested_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, t.DeviceID, t.Direction, t.Path, t.Size, t.SHA256, p.UserID, entity.Timestamp(now), entity.Timestamp(now.Add(TransferTTL))); err != nil {
			return t, err
		}
		payload := map[string]any{"transferId": t.ID, "path": t.Path}
		if t.Direction == "upload" {
			payload = map[string]any{"transferId": t.ID, "path": t.Path, "size": t.Size, "sha256": t.SHA256}
		}
		if _, err := d.send(ctx, t.DeviceID, kind, payload, p.UserID); err != nil {
			_, _ = d.DB.ExecContext(ctx, `DELETE FROM file_transfer WHERE id = ?`, t.ID)
			if errors.Is(err, devices.ErrNotFound) {
				return t, huma.Error404NotFound("not found")
			}
			return t, err
		}
		d.Audit(ctx, "device."+kind, "device/"+t.DeviceID, map[string]string{"path": t.Path})
		return get(ctx, t.ID)
	}

	huma.Register(api, huma.Operation{OperationID: "get-device-command", Method: http.MethodGet, Path: Prefix + "/devices/{id}/commands/{command}", Tags: []string{"Devices"}, Summary: "One command and its result"},
		func(ctx context.Context, in *struct {
			ID      string `path:"id"`
			Command string `path:"command"`
		}) (*struct{ Body *devices.Command }, error) {
			p, err := allowed(ctx, "devices.view", in.ID)
			if err != nil {
				return nil, err
			}
			c, err := d.Devices.Command(ctx, in.Command)
			if err != nil || !d.Devices.SameDevice(ctx, in.ID, c.DeviceID) {
				return nil, huma.Error404NotFound("not found")
			}
			// Folder listings show file names.
			if strings.HasPrefix(c.Kind, "file_") {
				if !p.CanDevice("devices.files", in.ID) {
					return nil, crud.Err(auth.ErrForbidden)
				}
			}
			r := devices.Redacted(*c)
			return &struct{ Body *devices.Command }{&r}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-transfers", Method: http.MethodGet, Path: Prefix + "/devices/{id}/transfers", Tags: tags, Summary: "Recent file transfers"},
		func(ctx context.Context, in *idPath) (*struct{ Body []Transfer }, error) {
			if _, err := allowed(ctx, "devices.files", in.ID); err != nil {
				return nil, err
			}
			l, err := query(ctx, d, ScanTransfer, `SELECT `+TransferCols+` FROM file_transfer WHERE device_id IN (SELECT id FROM device WHERE ?1 IN (id, parent_id)) ORDER BY created_at DESC LIMIT 50`, in.ID)
			return &struct{ Body []Transfer }{l}, err
		})

	huma.Register(api, huma.Operation{OperationID: "download-from-device", Method: http.MethodPost, Path: Prefix + "/devices/{id}/transfers", Tags: tags, Summary: "Ask a device for a file", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Path string `json:"path"`
			}
		}) (*struct{ Body Transfer }, error) {
			p, err := allowed(ctx, "devices.files", in.ID)
			if err != nil {
				return nil, err
			}
			fp, err := cleanPath(in.Body.Path)
			if err != nil {
				return nil, err
			}
			t, err := start(ctx, p, Transfer{ID: ids.New(), DeviceID: in.ID, Direction: "download", Path: fp})
			return &struct{ Body Transfer }{t}, err
		})

	huma.Register(api, huma.Operation{OperationID: "upload-to-device", Method: http.MethodPost, Path: Prefix + "/devices/{id}/uploads", Tags: tags, Summary: "Send a file to a device", DefaultStatus: http.StatusCreated,
		MaxBodyBytes: 2 << 30, BodyReadTimeout: -1, Metadata: holding("devices.files.write")},
		func(ctx context.Context, in *struct {
			ID      string `path:"id"`
			RawBody huma.MultipartFormFiles[fileUpload]
		}) (*struct{ Body Transfer }, error) {
			p, err := allowed(ctx, "devices.files.write", in.ID)
			if err != nil {
				return nil, err
			}
			f := in.RawBody.Data()
			defer f.File.Close()
			fp, err := cleanPath(f.Path)
			if err != nil {
				return nil, err
			}
			id := ids.New()
			if err := os.MkdirAll(filepath.Dir(d.TransferFile(id)), 0o700); err != nil {
				return nil, err
			}
			out, err := os.OpenFile(d.TransferFile(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			h := sha256.New()
			size, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(f.File, maxBytes()+1))
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err == nil && size > maxBytes() {
				err = unprocessable("the file is larger than %d MB", d.Cfg.Transfers.MaxMB)
			}
			if err != nil {
				os.Remove(d.TransferFile(id))
				return nil, err
			}
			t, err := start(ctx, p, Transfer{ID: id, DeviceID: in.ID, Direction: "upload", Path: fp, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))})
			if err != nil {
				os.Remove(d.TransferFile(id))
			}
			return &struct{ Body Transfer }{t}, err
		})

	huma.Register(api, huma.Operation{OperationID: "get-transfer-content", Method: http.MethodGet, Path: Prefix + "/transfers/{id}/content", Tags: tags, Summary: "Save a file fetched from a device"},
		func(ctx context.Context, in *idPath) (*huma.StreamResponse, error) {
			t, err := get(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if _, err := allowed(ctx, "devices.files", t.DeviceID); err != nil {
				return nil, err
			}
			if t.Direction != "download" || t.Status != "done" {
				return nil, huma.Error404NotFound("the file is not here")
			}
			f, err := os.Open(d.TransferFile(t.ID))
			if err != nil {
				return nil, huma.Error404NotFound("the file is gone")
			}
			d.Audit(ctx, "device.file_saved", "device/"+t.DeviceID, map[string]string{"path": t.Path})
			disposition := mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(t.Path)})
			return &huma.StreamResponse{Body: func(hctx huma.Context) {
				defer f.Close()
				hctx.SetHeader("Content-Type", "application/octet-stream")
				hctx.SetHeader("Content-Disposition", disposition)
				_, _ = io.Copy(hctx.BodyWriter(), f)
			}}, nil
		})
}
