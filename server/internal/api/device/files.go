package device

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/danielgtaylor/huma/v2"

	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/domainlist"
)

// chunkSize is the most one transfer request carries.
const chunkSize = 1 << 20

// ownTransfer loads a live transfer of the calling device.
func ownTransfer(ctx context.Context, d *Deps, id, direction string) (v1.Transfer, error) {
	var t v1.Transfer
	dev, err := need(ctx)
	if err != nil {
		return t, err
	}
	err = d.DB.QueryRowContext(ctx, `SELECT `+v1.TransferCols+` FROM file_transfer WHERE id = ? AND device_id = ? AND direction = ? AND status IN ('pending', 'transferring')`,
		id, dev, direction).Scan(v1.ScanTransfer(&t)...)
	if errors.Is(err, sql.ErrNoRows) {
		return t, huma.Error404NotFound("no such transfer")
	}
	return t, err
}

// Received reports how much of an upload the server has.
type Received struct {
	Received int64 `json:"received"`
}

func registerFiles(api huma.API, d *Deps, tags []string) {
	// The device sends a file it was asked for, in order. After an interruption
	// a 409 carries the offset to resume from.
	huma.Register(api, huma.Operation{OperationID: "device-put-chunk", Method: http.MethodPut, Path: Prefix + "/transfers/{id}", Tags: tags, Summary: "Send the next part of a file (1 MiB at most)", MaxBodyBytes: chunkSize},
		func(ctx context.Context, in *struct {
			ID      string `path:"id"`
			Offset  int64  `query:"offset" minimum:"0"`
			Total   int64  `query:"total" minimum:"0" required:"true"`
			RawBody []byte
		}) (*struct{ Body Received }, error) {
			t, err := ownTransfer(ctx, d, in.ID, "download")
			if err != nil {
				return nil, err
			}
			if in.Total > int64(d.Cfg.Transfers.MaxMB)<<20 {
				_, _ = d.DB.ExecContext(ctx, `UPDATE file_transfer SET status = 'failed', error = 'the file is too large' WHERE id = ?`, t.ID)
				return nil, huma.Error422UnprocessableEntity("the file is too large")
			}
			if in.Offset != t.Received {
				return nil, huma.Error409Conflict("wrong offset", &huma.ErrorDetail{Location: "query.offset", Value: t.Received})
			}
			if t.Received+int64(len(in.RawBody)) > in.Total {
				return nil, huma.Error422UnprocessableEntity("more bytes than the stated total")
			}
			if err := os.MkdirAll(filepath.Dir(d.TransferFile(t.ID)), 0o700); err != nil {
				return nil, err
			}
			f, err := os.OpenFile(d.TransferFile(t.ID), os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			_, err = f.WriteAt(in.RawBody, in.Offset)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return nil, err
			}
			got, status, sum := t.Received+int64(len(in.RawBody)), "transferring", ""
			if got == in.Total {
				h := sha256.New()
				r, err := os.Open(d.TransferFile(t.ID))
				if err != nil {
					return nil, err
				}
				_, err = io.Copy(h, r)
				r.Close()
				if err != nil {
					return nil, err
				}
				status, sum = "done", hex.EncodeToString(h.Sum(nil))
			}
			if _, err := d.DB.ExecContext(ctx, `UPDATE file_transfer SET size = ?, received = ?, status = ?, sha256 = ? WHERE id = ?`, in.Total, got, status, sum, t.ID); err != nil {
				return nil, err
			}
			if d.Hub != nil {
				d.Hub.EventDevice("transfer.updated", map[string]string{"id": t.ID, "deviceId": t.DeviceID, "status": status}, t.DeviceID)
			}
			return &struct{ Body Received }{Received{got}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-get-chunk", Method: http.MethodGet, Path: Prefix + "/transfers/{id}", Tags: tags, Summary: "Fetch part of a file a parent sent (1 MiB at most)"},
		func(ctx context.Context, in *struct {
			ID     string `path:"id"`
			Offset int64  `query:"offset" minimum:"0"`
		}) (*struct {
			ContentType string `header:"Content-Type"`
			Body        []byte
		}, error) {
			t, err := ownTransfer(ctx, d, in.ID, "upload")
			if err != nil {
				return nil, err
			}
			f, err := os.Open(d.TransferFile(t.ID))
			if err != nil {
				return nil, huma.Error404NotFound("the file is gone")
			}
			defer f.Close()
			buf := make([]byte, min(chunkSize, max(0, t.Size-in.Offset)))
			if _, err := f.ReadAt(buf, in.Offset); err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			return &struct {
				ContentType string `header:"Content-Type"`
				Body        []byte
			}{"application/octet-stream", buf}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-get-list", Method: http.MethodGet, Path: Prefix + "/lists/{hash}", Tags: tags, Summary: "A downloaded domain list named in the bundle, one domain per line"},
		func(ctx context.Context, in *struct {
			Hash string `path:"hash"`
		}) (*struct {
			ContentType string `header:"Content-Type"`
			Body        []byte
		}, error) {
			if _, err := need(ctx); err != nil {
				return nil, err
			}
			if !domainlist.IsHash(in.Hash) {
				return nil, huma.Error404NotFound("not found")
			}
			b, err := os.ReadFile(domainlist.Path(d.Cfg.DataDir, in.Hash))
			if err != nil {
				return nil, huma.Error404NotFound("not found")
			}
			return &struct {
				ContentType string `header:"Content-Type"`
				Body        []byte
			}{"text/plain; charset=utf-8", b}, nil
		})
}

// finishTransfer closes the transfer behind a file command's result.
func finishTransfer(ctx context.Context, d *Deps, cmd *devices.Command, ok bool, result json.RawMessage) error {
	if cmd.Kind != "file_get" && cmd.Kind != "file_put" {
		return nil
	}
	var p struct {
		TransferID string `json:"transferId"`
	}
	if err := json.Unmarshal(cmd.Payload, &p); err != nil {
		return nil
	}
	var r struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(result, &r)
	switch {
	case !ok:
		_, err := d.DB.ExecContext(ctx, `UPDATE file_transfer SET status = 'failed', error = ? WHERE id = ? AND device_id = ?`, r.Error, p.TransferID, cmd.DeviceID)
		return err
	case cmd.Kind == "file_put":
		_, err := d.DB.ExecContext(ctx, `UPDATE file_transfer SET status = 'done', received = size WHERE id = ? AND device_id = ?`, p.TransferID, cmd.DeviceID)
		return err
	}
	return nil
}
