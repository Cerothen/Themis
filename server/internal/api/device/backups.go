package device

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/appfiles"
	"github.com/Cerothen/themis/server/internal/devices"
)

// saving lets one backup at a time into the library, so that an answer a device repeats waits for the first.
var saving sync.Mutex

// writing keeps a part from being written into a file that is on its way into the library.
var writing sync.Mutex

// openBackup returns a backup_app command that waits for the calling device, or nil.
func openBackup(ctx context.Context, d *Deps, dev, id string) (*devices.Command, error) {
	c, err := d.Devices.Command(ctx, id)
	if errors.Is(err, devices.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c.DeviceID != dev || c.Kind != "backup_app" || c.Status != "queued" && c.Status != "delivered" {
		return nil, nil
	}
	return c, nil
}

// registerBackups takes installers from devices. The parts lie with the transferred files, whose
// clean-up removes what a device never finished.
func registerBackups(api huma.API, d *Deps, tags []string) {
	huma.Register(api, huma.Operation{OperationID: "device-put-app-backup", Method: http.MethodPut, Path: Prefix + "/app-backups/{id}", Tags: tags, MaxBodyBytes: chunkSize,
		Summary: "Send the next part (1 MiB at most) of the installer that a backup_app command asks for: an .apk, or a zip of the app's parts. Offset 0 starts again; go on from the number in the answer. The command's result needs the file's sha256"},
		func(ctx context.Context, in *struct {
			ID      string `path:"id"`
			Offset  int64  `query:"offset" minimum:"0"`
			Total   int64  `query:"total" minimum:"1" required:"true"`
			RawBody []byte
		}) (*struct{ Body Received }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			c, err := openBackup(ctx, d, dev, in.ID)
			if err != nil {
				return nil, err
			}
			if c == nil {
				return nil, huma.Error404NotFound("no such backup")
			}
			if in.Total > appfiles.MaxSize {
				return nil, huma.Error422UnprocessableEntity("the app is too large to keep")
			}
			if in.Offset+int64(len(in.RawBody)) > in.Total {
				return nil, huma.Error422UnprocessableEntity("more bytes than the stated total")
			}
			writing.Lock()
			defer writing.Unlock()
			file := d.TransferFile(c.ID)
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				return nil, err
			}
			f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			if in.Offset == 0 {
				if err := f.Truncate(0); err != nil {
					return nil, err
				}
			}
			fi, err := f.Stat()
			if err != nil {
				return nil, err
			}
			if fi.Size() != in.Offset {
				// The answer to an earlier part got lost, or the file was cleaned up in between.
				return &struct{ Body Received }{Received{fi.Size()}}, nil
			}
			if _, err := f.WriteAt(in.RawBody, in.Offset); err != nil {
				_ = f.Truncate(in.Offset)
				return nil, err
			}
			return &struct{ Body Received }{Received{in.Offset + int64(len(in.RawBody))}}, nil
		})
}

// finishBackup puts what a device sent for a backup_app command into the library before the command
// ends, and writes what came of it into the result. The caller unlocks once the command has ended.
func finishBackup(ctx context.Context, d *Deps, dev, id string, r *CommandResult) (unlock func(), err error) {
	c, err := openBackup(ctx, d, dev, id)
	if err != nil || c == nil {
		return func() {}, err
	}
	saving.Lock()
	ended := false
	defer func() { // also after a panic
		if !ended {
			saving.Unlock()
		}
	}()
	// Another request may have ended it in the meantime.
	if c, err = openBackup(ctx, d, dev, id); err != nil {
		return nil, err
	}
	if c == nil {
		return func() {}, nil
	}
	// Under another name, so that parts sent from now on don't change what is checked.
	sent := d.TransferFile(c.ID)
	file := sent + ".all"
	writing.Lock()
	err = os.Rename(sent, file)
	writing.Unlock()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	defer os.Remove(sent)
	defer os.Remove(file)
	if !r.OK {
		ended = true
		return saving.Unlock, nil
	}
	var p v1.BackupRequest
	var said struct {
		SHA256 string `json:"sha256"`
	}
	_ = json.Unmarshal(c.Payload, &p)
	_ = json.Unmarshal(r.Result, &said)
	out := map[string]string{}
	// A device that stops waiting for the answer doesn't undo the work.
	ctx = context.WithoutCancel(ctx)
	f, had, err := d.AppFiles.AddSaved(ctx, file, p.Package, said.SHA256, p.Name, c.CreatedBy)
	switch {
	case errors.Is(err, os.ErrNotExist):
		r.OK, out["error"] = false, "the file didn't arrive; try again"
	case errors.Is(err, appfiles.ErrInvalid):
		r.OK, out["error"] = false, strings.TrimPrefix(err.Error(), appfiles.ErrInvalid.Error()+"\n")
	case err != nil:
		return nil, err
	default:
		out["fileId"], out["message"] = f.ID, strings.TrimSpace("Saved "+f.Name+" "+f.Version)
		if had {
			out["message"] = f.Name + " " + f.Version + " was in the library already"
		} else {
			d.InstallRequired(ctx, "")
		}
	}
	if r.Result, err = json.Marshal(out); err != nil {
		return nil, err
	}
	ended = true
	return saving.Unlock, nil
}
