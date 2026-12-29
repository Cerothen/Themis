package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Cerothen/themis/server/internal/api/crud"
)

// BackupRequest is the payload of backup_app: the device sends the app's installer to the library.
type BackupRequest struct {
	Package string `json:"package"`
	// Name is what the device calls the app; filled in here.
	Name string `json:"name,omitempty"`
}

// checkBackup checks which app a backup_app command names. The device has to list it.
func (d *Deps) checkBackup(ctx context.Context, device string, c *CommandRequest) error {
	var in BackupRequest
	if err := json.Unmarshal(c.Payload, &in); err != nil || !androidID.MatchString(in.Package) {
		return unprocessable("give a package id such as com.example.app")
	}
	// Its installer may hold a device's own settings; versions of it are kept under Agents.
	if own, err := d.Devices.IsOwnApp(ctx, device, in.Package); err != nil {
		return err
	} else if own {
		return unprocessable("the app that manages the device is kept under Agents")
	}
	use, err := d.Devices.InUse(ctx, device)
	if err != nil {
		return crud.Err(err)
	}
	err = d.DB.QueryRowContext(ctx, `SELECT a.label FROM device_app x JOIN app a ON a.package_name = x.package_name JOIN device d ON d.id = x.device_id
		WHERE x.device_id = ? AND x.package_name = ? AND d.os = 'android'`, use, in.Package).Scan(&in.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return unprocessable("this app isn't on the device, or its system can't back up apps")
	}
	if err != nil {
		return err
	}
	c.Payload, err = json.Marshal(in)
	return err
}
