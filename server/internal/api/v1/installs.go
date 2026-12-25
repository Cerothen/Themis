package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/appfiles"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
)

// installRequest is the payload of install_app, package_* and install_manager.
type installRequest struct {
	// Source is where the app comes from; for the package commands Manager says the same.
	Source  string `json:"source,omitempty"`
	Manager string `json:"manager,omitempty"`
	ID      string `json:"id,omitempty"`
	Query   string `json:"query,omitempty"`
	// Name is only for people.
	Name string `json:"name,omitempty"`
	// Package is the id under which the device will list it, filled in here where it is known.
	Package string `json:"package,omitempty"`
	// File is filled in here from ID, for the source "file".
	File *appfiles.File `json:"file,omitempty"`
	// Required says that a software group asks for it, not a person.
	Required bool `json:"required,omitempty"`
}

// fromLibrary is the request for a software of the library, wherever devices get it from.
func fromLibrary(f *appfiles.File) installRequest {
	r := installRequest{Source: f.Source, ID: f.StoreID, Name: f.Name, Package: f.PackageName}
	if f.Source == appfiles.SourceFile {
		r.ID, r.File = f.ID, f
	}
	return r
}

// storeID checks what a store or package manager calls an app.
func storeID(source, id string) error {
	switch {
	case source == "play" && !androidID.MatchString(id):
		return unprocessable("give a package id such as com.example.app")
	case source == "appstore" && !appleID.MatchString(id):
		return unprocessable("give the number from the App Store address, such as 1234567890")
	case !packageID.MatchString(id):
		return unprocessable("give the package's id, such as Mozilla.Firefox")
	}
	return nil
}

// fits reports why a device can't have a software of the library, or nil.
func (d *Deps) fits(ctx context.Context, device string, f *appfiles.File) error {
	var os string
	var sdk int
	if err := d.DB.QueryRowContext(ctx, `SELECT os, sdk FROM device WHERE id = ?`, device).Scan(&os, &sdk); err != nil {
		return crud.Err(err)
	}
	if os != f.OS {
		return unprocessable("%s is for another system", f.Name)
	}
	if sdk > 0 && f.MinSDK > sdk {
		return unprocessable("%s needs a newer Android", f.Name)
	}
	return nil
}

var (
	androidID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	appleID   = regexp.MustCompile(`^[0-9]{3,15}$`)
	// packageID never starts with a dash: it stands on a command line.
	packageID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+/@-]{0,254}$`)

	installSources = map[string]string{"file": "", "play": "android", "appstore": "ios", "winget": "windows", "chocolatey": "windows", "unigetui": "windows"}
	managers       = map[string]bool{"winget": true, "chocolatey": true, "unigetui": true}
)

// checkInstall checks what an install command names, and adds what the device needs to know about an uploaded file.
func (d *Deps) checkInstall(ctx context.Context, device string, c *CommandRequest) error {
	switch c.Kind {
	case "install_app", "package_search", "package_update", "package_uninstall", "install_manager":
	default:
		return nil
	}
	var in installRequest
	if err := json.Unmarshal(c.Payload, &in); err != nil {
		return unprocessable("say what to install")
	}
	in.File, in.Package, in.Required = nil, "", false
	if c.Kind == "install_app" {
		if _, ok := installSources[in.Source]; !ok {
			return unprocessable("unknown source %q", in.Source)
		}
	} else if !managers[in.Manager] {
		return unprocessable("unknown package manager %q", in.Manager)
	}
	switch {
	case c.Kind == "install_manager":
	case c.Kind == "package_search":
		if n := len([]rune(in.Query)); n < 2 || n > 100 || in.Query[0] == '-' {
			return unprocessable("search for 2 to 100 characters")
		}
	case in.Source == appfiles.SourceFile:
		f, err := d.AppFiles.Get(ctx, in.ID)
		if errors.Is(err, appfiles.ErrNotFound) {
			return unprocessable("this file is no longer on the server")
		}
		if err != nil {
			return err
		}
		if err := d.fits(ctx, device, f); err != nil {
			return err
		}
		in = fromLibrary(f)
	default:
		if err := storeID(in.Source, in.ID); err != nil {
			return err
		}
		if in.Source == "play" {
			in.Package = in.ID
		}
	}
	b, err := json.Marshal(in)
	c.Payload = b
	return err
}

type appUpload struct {
	File      huma.FormFile `form:"file" required:"true"`
	Name      string        `form:"name" required:"false" maxLength:"120" doc:"Without one it is read from the file"`
	OS        string        `form:"os" required:"false" enum:"android,ios,windows,macos" doc:"Refuses a file for another system"`
	Package   string        `form:"packageName" required:"false" maxLength:"255" doc:"The id that software groups use, such as vlc.exe; read from an Android app"`
	Version   string        `form:"version" required:"false" maxLength:"100" doc:"Read from an Android app, and from an .exe when left out"`
	Arguments string        `form:"arguments" required:"false" maxLength:"500" doc:"Windows: passed to the installer so that it asks no questions, such as /S"`
}

// StoreEntry adds an app of a store or a package manager to the library.
type StoreEntry struct {
	Source  string `json:"source" enum:"play,appstore,winget,chocolatey"`
	StoreID string `json:"storeId" minLength:"1" maxLength:"255" doc:"What the store calls it: a package id, or the number from the App Store address"`
	Name    string `json:"name,omitempty" maxLength:"120"`
	Package string `json:"packageName,omitempty" maxLength:"255" doc:"The id that software groups use, where it is another one"`
}

// SoftwareEdit is what a person may change about a software.
type SoftwareEdit struct {
	Name      string `json:"name" minLength:"1" maxLength:"120"`
	Package   string `json:"packageName,omitempty" maxLength:"255" doc:"Ignored for Android, where the app says it"`
	Version   string `json:"version,omitempty" maxLength:"100" doc:"Ignored for Android, where the app says it"`
	Arguments string `json:"arguments,omitempty" maxLength:"500"`
}

// SoftwarePush puts software on several devices.
type SoftwarePush struct {
	FileIDs   []string `json:"fileIds" minItems:"1" maxItems:"100"`
	DeviceIDs []string `json:"deviceIds" minItems:"1" maxItems:"500"`
}

// PushResult is what came of one software for one device.
type PushResult struct {
	FileID   string `json:"fileId"`
	DeviceID string `json:"deviceId"`
	Command  string `json:"command,omitempty" doc:"The id of the command that was sent"`
	Error    string `json:"error,omitempty"`
}

// pushFile sends the command to install a software of the library to one device.
func (d *Deps) pushFile(ctx context.Context, dev, file, by string) (*devices.Command, error) {
	payload, _ := json.Marshal(installRequest{Source: appfiles.SourceFile, ID: file})
	c := CommandRequest{Kind: "install_app", Payload: payload}
	if err := d.checkInstall(ctx, dev, &c); err != nil {
		return nil, err
	}
	to, err := d.target(ctx, dev, c.Kind, c.Payload)
	if err != nil {
		return nil, err
	}
	cmd, err := d.Devices.Enqueue(ctx, to, c.Kind, c.Payload, by)
	if err != nil {
		return nil, err
	}
	if d.Hub != nil {
		d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
	}
	d.Audit(ctx, "device.command.install_app", "device/"+dev, map[string]string{"command": cmd.ID, "software": d.SoftwareOf(ctx, c.Kind, c.Payload)})
	return cmd, nil
}

func registerInstalls(api huma.API, d *Deps) {
	tags := []string{"Software"}
	require := func(ctx context.Context) (*auth.Principal, error) {
		p, err := signedIn(ctx)
		if err != nil {
			return nil, err
		}
		if err := auth.Require(p, "devices.install"); err != nil {
			return nil, crud.Err(err)
		}
		return p, nil
	}
	fail := func(err error) error {
		switch {
		case errors.Is(err, appfiles.ErrNotFound):
			return huma.Error404NotFound("not found")
		case errors.Is(err, appfiles.ErrInvalid):
			return huma.Error422UnprocessableEntity(err.Error())
		}
		return err
	}
	huma.Register(api, huma.Operation{OperationID: "list-app-files", Method: http.MethodGet, Path: Prefix + "/app-files", Tags: tags, Summary: "The software library: uploaded installers, and apps of stores and package managers"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []appfiles.File }, error) {
			if _, err := require(ctx); err != nil {
				return nil, err
			}
			l, err := d.AppFiles.List(ctx)
			return &struct{ Body []appfiles.File }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "upload-app-file", Method: http.MethodPost, Path: Prefix + "/app-files", Tags: tags,
		Summary:       "Upload an installer (.apk, .apks, .apkm, .xapk, .exe, .msi, .msix, .appx, .pkg, .dmg). The first copy of a software is the active one",
		DefaultStatus: http.StatusCreated, MaxBodyBytes: appfiles.MaxSize + 1<<20, BodyReadTimeout: -1, Metadata: holding("devices.install")},
		func(ctx context.Context, in *struct {
			RawBody huma.MultipartFormFiles[appUpload]
		}) (*struct{ Body *appfiles.File }, error) {
			p, err := require(ctx)
			if err != nil {
				return nil, err
			}
			f := in.RawBody.Data()
			defer f.File.Close()
			out, err := d.AppFiles.Add(ctx, appfiles.File{Name: f.Name, OS: f.OS, FileName: f.File.Filename, PackageName: f.Package, Version: f.Version, Arguments: f.Arguments}, p.UserID, f.File)
			if err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.uploaded", "app-file/"+out.ID, map[string]string{"name": out.Name, "file": out.FileName, "version": out.Version})
			d.InstallRequired(ctx, "")
			return &struct{ Body *appfiles.File }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "add-store-app", Method: http.MethodPost, Path: Prefix + "/app-files/store", Tags: tags, Summary: "Add an app of a store or a package manager to the library", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct{ Body StoreEntry }) (*struct{ Body *appfiles.File }, error) {
			p, err := require(ctx)
			if err != nil {
				return nil, err
			}
			if err := storeID(in.Body.Source, in.Body.StoreID); err != nil {
				return nil, err
			}
			out, err := d.AppFiles.AddEntry(ctx, appfiles.File{Source: in.Body.Source, StoreID: in.Body.StoreID, Name: in.Body.Name, PackageName: in.Body.Package}, p.UserID)
			if err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.added", "app-file/"+out.ID, map[string]string{"name": out.Name, "source": out.Source})
			d.InstallRequired(ctx, "")
			return &struct{ Body *appfiles.File }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "update-app-file", Method: http.MethodPut, Path: Prefix + "/app-files/{id}", Tags: tags, Summary: "Change a software's name, id, version or arguments"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body SoftwareEdit
		}) (*struct{ Body *appfiles.File }, error) {
			if _, err := require(ctx); err != nil {
				return nil, err
			}
			out, err := d.AppFiles.Update(ctx, in.ID, appfiles.File{Name: in.Body.Name, PackageName: in.Body.Package, Version: in.Body.Version, Arguments: in.Body.Arguments})
			if err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.updated", "app-file/"+in.ID, in.Body)
			d.InstallRequired(ctx, "")
			return &struct{ Body *appfiles.File }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "activate-app-file", Method: http.MethodPut, Path: Prefix + "/app-files/{id}/active", Tags: tags, Summary: "Make this version the one devices get when a software group asks for the software"},
		func(ctx context.Context, in *idPath) (*struct{ Body *appfiles.File }, error) {
			if _, err := require(ctx); err != nil {
				return nil, err
			}
			out, err := d.AppFiles.Activate(ctx, in.ID)
			if err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.activated", "app-file/"+in.ID, map[string]string{"name": out.Name, "version": out.Version})
			d.InstallRequired(ctx, "")
			return &struct{ Body *appfiles.File }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "push-software", Method: http.MethodPost, Path: Prefix + "/app-files/push", Tags: tags, Summary: "Install software of the library on several devices. Each pair answers for itself"},
		func(ctx context.Context, in *struct{ Body SoftwarePush }) (*struct{ Body []PushResult }, error) {
			p, err := require(ctx)
			if err != nil {
				return nil, err
			}
			out := []PushResult{}
			for _, dev := range in.Body.DeviceIDs {
				seen := d.mayDevice(ctx, p, "devices.install", dev)
				for _, file := range in.Body.FileIDs {
					r := PushResult{FileID: file, DeviceID: dev}
					var cmd *devices.Command
					err := seen
					if err == nil {
						cmd, err = d.pushFile(ctx, dev, file, p.UserID)
					}
					if err != nil {
						r.Error = err.Error()
					} else {
						r.Command = cmd.ID
					}
					out = append(out, r)
				}
			}
			return &struct{ Body []PushResult }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-app-file", Method: http.MethodDelete, Path: Prefix + "/app-files/{id}", Tags: tags, Summary: "Delete a software; devices keep the app. The active version goes last", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if _, err := require(ctx); err != nil {
				return nil, err
			}
			f, err := d.AppFiles.Get(ctx, in.ID)
			if err != nil {
				return nil, fail(err)
			}
			if err := d.AppFiles.Delete(ctx, in.ID); err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.deleted", "app-file/"+in.ID, map[string]string{"name": f.Name, "version": f.Version})
			return nil, nil
		})
}
