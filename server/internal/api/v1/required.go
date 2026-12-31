package v1

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/appfiles"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
)

// An app that a device should have and hasn't is asked for again after an hour, then after twice
// as long each time, up to a day.
const (
	firstRetry = time.Hour
	lastRetry  = 24 * time.Hour
	retryDays  = 7
)

// DeviceSoftware is the software groups whose apps have to be on a device.
type DeviceSoftware struct {
	SoftwareGroupIDs []string `json:"softwareGroupIds"`
}

// RequiredApp is an app that a software group asks for on a device.
type RequiredApp struct {
	Package          string   `json:"package"`
	Name             string   `json:"name"`
	Groups           []string `json:"groups" doc:"Names of the software groups that ask for it"`
	Source           string   `json:"source,omitempty" enum:"file,play,appstore,winget,chocolatey" doc:"Where the device gets it: the active copy in the library, else Google Play on Android. Missing when there is no way"`
	FileID           string   `json:"fileId,omitempty" doc:"The active copy in the library"`
	Version          string   `json:"version,omitempty" doc:"The version of the active copy"`
	InstalledVersion string   `json:"installedVersion,omitempty"`
	State            string   `json:"state" enum:"installed,outdated,waiting,installing,failed,asked,no_source,too_old,unknown" doc:"waiting: the device hasn't fetched the command yet; asked: a person has to confirm on the device; no_source: nothing to install it from; too_old: needs a newer Android; unknown: the device hasn't listed its apps"`
	Message          string   `json:"message,omitempty" doc:"What the device last said"`
	NextTry          string   `json:"nextTry,omitempty" format:"date-time"`

	request installRequest
	due     bool
}

// attempt is an install_app command for an app.
type attempt struct {
	id, pkg, status, at, message string
	required                     bool
}

// Required lists what the software groups of a device ask for, and how far that is, for one of its accounts.
func (d *Deps) Required(ctx context.Context, device string) ([]RequiredApp, error) {
	out := []RequiredApp{}
	var os string
	var sdk int
	if err := d.DB.QueryRowContext(ctx, `SELECT os, sdk FROM device WHERE id = ?`, device).Scan(&os, &sdk); err != nil {
		return nil, err
	}
	at := map[string]int{}
	if err := d.each(ctx, `SELECT m.package_name, g.name, coalesce((SELECT nullif(label, '') FROM app a WHERE a.package_name = m.package_name), '')
		FROM device_software s JOIN software_group g ON g.id = s.software_group_id JOIN software_group_member m ON m.group_id = g.id
		WHERE s.device_id = (SELECT coalesce(parent_id, id) FROM device WHERE id = ?) AND g.os = ? ORDER BY m.package_name, g.name`, []any{device, os}, func(scan func(...any) error) error {
		var pkg, group, label string
		if err := scan(&pkg, &group, &label); err != nil {
			return err
		}
		k := strings.ToLower(pkg)
		if strings.HasPrefix(k, "publisher:") { // everything of a maker, not something to install
			return nil
		}
		if i, ok := at[k]; ok {
			out[i].Groups = append(out[i].Groups, group)
			return nil
		}
		at[k] = len(out)
		out = append(out, RequiredApp{Package: pkg, Name: label, Groups: []string{group}})
		return nil
	}); err != nil || len(out) == 0 {
		return out, err
	}

	installed := map[string]string{}
	if err := d.each(ctx, `SELECT lower(package_name), version FROM device_app WHERE device_id = ?`, []any{device}, func(scan func(...any) error) error {
		var pkg, version string
		err := scan(&pkg, &version)
		installed[pkg] = version
		return err
	}); err != nil {
		return nil, err
	}
	library := map[string]*appfiles.File{}
	files, err := d.AppFiles.List(ctx)
	if err != nil {
		return nil, err
	}
	for i, f := range files {
		if f.Active && f.OS == os && f.PackageName != "" {
			library[strings.ToLower(f.PackageName)] = &files[i]
		}
	}
	tried := map[string][]attempt{}
	if err := d.each(ctx, `SELECT coalesce(json_extract(payload_json, '$.id'), ''), lower(coalesce(json_extract(payload_json, '$.package'), '')), status, coalesce(acked_at, created_at),
			CASE WHEN json_valid(result_json) THEN coalesce(json_extract(result_json, '$.error'), json_extract(result_json, '$.message'), '') ELSE '' END, coalesce(json_extract(payload_json, '$.required'), 0)
		FROM device_command WHERE device_id = ? AND kind = 'install_app' AND (status IN ('queued', 'delivered') OR created_at >= ?) ORDER BY id`,
		[]any{device, entity.Timestamp(d.Now().AddDate(0, 0, -retryDays))}, func(scan func(...any) error) error {
			var a attempt
			err := scan(&a.id, &a.pkg, &a.status, &a.at, &a.message, &a.required)
			tried[a.pkg] = append(tried[a.pkg], a)
			return err
		}); err != nil {
		return nil, err
	}

	kept := out[:0]
	for _, r := range out {
		if own, err := d.Devices.IsOwnApp(ctx, device, r.Package); err != nil {
			return nil, err
		} else if own {
			continue
		}
		f := library[strings.ToLower(r.Package)]
		switch {
		case f != nil:
			r.request, r.FileID, r.Version = fromLibrary(f), f.ID, f.Version
			r.Name = cmp.Or(r.Name, f.Name)
		case os == "android":
			r.request = installRequest{Source: "play", ID: r.Package, Package: r.Package}
		}
		r.Name = cmp.Or(r.Name, r.Package)
		r.Source = r.request.Source
		r.request.Name, r.request.Package, r.request.Required = r.Name, r.Package, true
		version, here := isInstalled(installed, r.Package)
		r.InstalledVersion = version
		d.stage(&r, tried[strings.ToLower(r.Package)], here, len(installed) > 0 || os == "ios", f != nil && sdk > 0 && f.MinSDK > sdk)
		kept = append(kept, r)
	}
	slices.SortStableFunc(kept, func(a, b RequiredApp) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return kept, nil
}

// stage says how far an app is, and whether it is time to ask the device for it.
func (d *Deps) stage(r *RequiredApp, tried []attempt, here, listed, tooOld bool) {
	r.State = "installed"
	if here && !older(r.InstalledVersion, r.Version) {
		return
	}
	last, count, done := attempt{}, 0, false
	for _, a := range tried {
		if a.status == "queued" || a.status == "delivered" {
			r.State = "waiting"
			if a.status == "delivered" {
				r.State = "installing"
			}
			return
		}
		if a.id != r.request.ID {
			continue
		}
		done = done || a.status == "done"
		if a.required {
			count++
		}
		last = a
	}
	// Programs don't always report the version their maker calls it by, so an update is asked for once.
	if here && done {
		return
	}
	r.Message = last.message
	switch {
	case here:
		r.State = "outdated"
	case r.Source == "":
		r.State = "no_source"
	case tooOld:
		r.State = "too_old"
	case last.status == "done":
		r.State = "asked"
	case last.status == "failed":
		r.State = "failed"
	case !listed:
		r.State = "unknown"
	default:
		r.State = "waiting"
	}
	if r.Source == "" || tooOld || !listed {
		return
	}
	// An iPhone never tells what is on it: ask once.
	if r.Source == "appstore" && done {
		return
	}
	if count > 0 {
		t, err := time.Parse(time.RFC3339Nano, last.at)
		if next := t.Add(min(firstRetry<<min(count-1, 10), lastRetry)); err == nil && d.Now().Before(next) {
			r.NextTry = entity.Timestamp(next)
			return
		}
	}
	r.due = true
}

// isInstalled finds an entry of a software group in the lower-case list of what a device has.
func isInstalled(installed map[string]string, entry string) (version string, ok bool) {
	e := strings.ToLower(strings.ReplaceAll(entry, "/", `\`))
	if v, ok := installed[strings.ToLower(entry)]; ok {
		return v, true
	}
	if !strings.Contains(e, `\`) {
		return "", false
	}
	if v, ok := installed[e]; ok {
		return v, true
	}
	if dir, ok := strings.CutSuffix(e, `\*`); ok {
		for x, v := range installed { // a folder within it
			if strings.HasPrefix(x, dir+`\`) {
				return v, true
			}
		}
		return "", false
	}
	v, ok := installed[e[strings.LastIndex(e, `\`)+1:]]
	return v, ok
}

// older compares versions number by number. Without a number in both it can't tell, and says no.
func older(have, want string) bool {
	split := func(v string) (out []int64) {
		for _, x := range strings.FieldsFunc(v, func(r rune) bool { return r < '0' || r > '9' }) {
			n, _ := strconv.ParseInt(x, 10, 64)
			out = append(out, n)
		}
		return out
	}
	a, b := split(have), split(want)
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for i := range max(len(a), len(b)) {
		var x, y int64
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// InstallRequired asks a device, or every device when it is empty, for the apps its software groups name and it hasn't.
func (d *Deps) InstallRequired(ctx context.Context, device string) {
	if d.Devices == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	d.requiring.Lock()
	defer d.requiring.Unlock()
	var agents []string
	err := d.each(ctx, `SELECT DISTINCT d.id FROM device d JOIN device_software s ON s.device_id = coalesce(d.parent_id, d.id) WHERE d.example = 0 AND ?1 IN ('', d.id)`, []any{device}, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		agents = append(agents, id)
		return err
	})
	for _, id := range agents {
		if e := d.installMissing(ctx, id); e != nil {
			err = cmp.Or(err, e)
		}
	}
	if err != nil {
		slog.Warn("installing required software", "err", err)
	}
}

func (d *Deps) installMissing(ctx context.Context, device string) error {
	l, err := d.Required(ctx, device)
	if err != nil {
		return err
	}
	for _, r := range l {
		if !r.due {
			continue
		}
		b, err := json.Marshal(r.request)
		if err != nil {
			return err
		}
		cmd, err := d.Devices.Enqueue(ctx, device, "install_app", b, "")
		if err != nil {
			return err
		}
		if d.Hub != nil {
			d.Hub.Deliver(ctx, cmd)
		}
		details, _ := json.Marshal(map[string]string{"command": cmd.ID, "software": r.Name, "group": strings.Join(r.Groups, ", ")})
		if _, err := d.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target, details_json, at) VALUES (?, 'server', '', 'device.command.install_app', ?, ?, ?)`,
			ids.New(), "device/"+device, string(details), entity.Timestamp(d.Now())); err != nil {
			return err
		}
	}
	return nil
}

// SoftwareOf names the software that a command installs, updates or removes; empty for other commands.
func (d *Deps) SoftwareOf(ctx context.Context, kind string, payload json.RawMessage) string {
	if !slices.Contains([]string{"install_app", "uninstall_app", "package_update", "package_uninstall", "install_manager", "backup_app"}, kind) {
		return ""
	}
	var p installRequest
	_ = json.Unmarshal(payload, &p)
	name := p.Name
	if name == "" && p.Package != "" {
		_ = d.DB.QueryRowContext(ctx, `SELECT label FROM app WHERE package_name = ?`, p.Package).Scan(&name)
	}
	name = cmp.Or(name, p.Package, p.ID, p.Manager)
	if p.File != nil && p.File.Version != "" {
		name += " " + p.File.Version
	}
	return name
}

// each runs a query and calls row for every line of the answer.
func (d *Deps) each(ctx context.Context, q string, args []any, row func(scan func(...any) error) error) error {
	rows, err := d.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

func registerRequired(api huma.API, d *Deps) {
	tags := []string{"Devices"}
	read := func(ctx context.Context, id string) (*struct{ Body DeviceSoftware }, error) {
		out := DeviceSoftware{SoftwareGroupIDs: []string{}}
		err := d.each(ctx, `SELECT software_group_id FROM device_software WHERE device_id = ? ORDER BY software_group_id`, []any{id}, func(scan func(...any) error) error {
			var g string
			err := scan(&g)
			out.SoftwareGroupIDs = append(out.SoftwareGroupIDs, g)
			return err
		})
		return &struct{ Body DeviceSoftware }{out}, err
	}
	huma.Register(api, huma.Operation{OperationID: "get-device-software-groups", Method: http.MethodGet, Path: Prefix + "/devices/{id}/software-groups", Tags: tags, Summary: "The software groups whose apps are installed on a device by themselves"},
		func(ctx context.Context, in *idPath) (*struct{ Body DeviceSoftware }, error) {
			if _, err := d.device(ctx, "devices.view", in.ID); err != nil {
				return nil, err
			}
			return read(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-device-software-groups", Method: http.MethodPut, Path: Prefix + "/devices/{id}/software-groups", Tags: tags, Summary: "Set the software groups whose apps are installed on a device by themselves (needs the device's edit lock; a change also needs devices.install)"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body DeviceSoftware
		}) (*struct{ Body DeviceSoftware }, error) {
			p, err := d.device(ctx, "devices.edit", in.ID)
			if err != nil {
				return nil, err
			}
			if err := crud.CheckLock(ctx, d.env, p, "device", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			old, err := read(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			want := slices.Clone(in.Body.SoftwareGroupIDs)
			slices.Sort(want)
			want = slices.Compact(want)
			if slices.Equal(want, old.Body.SoftwareGroupIDs) {
				return old, nil
			}
			if !p.CanDevice("devices.install", in.ID) {
				return nil, crud.Err(auth.ErrForbidden)
			}
			var os string
			var parent sql.NullString
			if err := d.DB.QueryRowContext(ctx, `SELECT os, parent_id FROM device WHERE id = ?`, in.ID).Scan(&os, &parent); err != nil {
				return nil, crud.Err(err)
			}
			if parent.Valid {
				return nil, unprocessable("this is a user account; set the software of its device")
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			if _, err := tx.ExecContext(ctx, `DELETE FROM device_software WHERE device_id = ?`, in.ID); err != nil {
				return nil, err
			}
			for i, g := range want {
				r, err := tx.ExecContext(ctx, `INSERT INTO device_software (device_id, software_group_id) SELECT ?, id FROM software_group WHERE id = ? AND os = ?`, in.ID, g, os)
				if err != nil {
					return nil, crud.Err(err)
				}
				if n, _ := r.RowsAffected(); n == 0 {
					return nil, fieldError(fmt.Sprintf("softwareGroupIds[%d]", i), "wrong_os")
				}
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			names := []string{}
			if err := d.each(ctx, `SELECT g.name FROM device_software s JOIN software_group g ON g.id = s.software_group_id WHERE s.device_id = ? ORDER BY g.name`, []any{in.ID}, func(scan func(...any) error) error {
				var n string
				err := scan(&n)
				names = append(names, n)
				return err
			}); err != nil {
				return nil, err
			}
			d.Audit(ctx, "device.software_set", "device/"+in.ID, map[string]any{"softwareGroupIds": want, "groups": names})
			d.Changed(ctx, "device", in.ID)
			return read(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "list-required-software", Method: http.MethodGet, Path: Prefix + "/devices/{id}/required-software", Tags: tags, Summary: "What a device's software groups ask for and how far that is, for the user account on its screen"},
		func(ctx context.Context, in *idPath) (*struct{ Body []RequiredApp }, error) {
			if _, err := d.device(ctx, "devices.view", in.ID); err != nil {
				return nil, err
			}
			use, err := d.Devices.InUse(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			l, err := d.Required(ctx, use)
			return &struct{ Body []RequiredApp }{l}, err
		})
}
