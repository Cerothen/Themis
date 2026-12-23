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
	// File is filled in here from ID, for the source "file".
	File *appfiles.File `json:"file,omitempty"`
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
func (d *Deps) checkInstall(ctx context.Context, c *CommandRequest) error {
	switch c.Kind {
	case "install_app", "package_search", "package_update", "package_uninstall", "install_manager":
	default:
		return nil
	}
	var in installRequest
	if err := json.Unmarshal(c.Payload, &in); err != nil {
		return unprocessable("say what to install")
	}
	in.File = nil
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
	case in.Source == "file":
		f, err := d.AppFiles.Get(ctx, in.ID)
		if errors.Is(err, appfiles.ErrNotFound) {
			return unprocessable("this file is no longer on the server")
		}
		if err != nil {
			return err
		}
		in.File, in.Name = f, f.Name
	case in.Source == "play" && !androidID.MatchString(in.ID):
		return unprocessable("give a package id such as com.example.app")
	case in.Source == "appstore" && !appleID.MatchString(in.ID):
		return unprocessable("give the number from the App Store address, such as 1234567890")
	case !packageID.MatchString(in.ID):
		return unprocessable("give the package's id, such as Mozilla.Firefox")
	}
	b, err := json.Marshal(in)
	c.Payload = b
	return err
}

type appUpload struct {
	File      huma.FormFile `form:"file" required:"true"`
	Name      string        `form:"name" required:"false" maxLength:"120"`
	Arguments string        `form:"arguments" required:"false" maxLength:"500" doc:"Windows: passed to the installer so that it asks no questions, such as /S"`
}

func registerInstalls(api huma.API, d *Deps) {
	tags := []string{"App files"}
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
	huma.Register(api, huma.Operation{OperationID: "list-app-files", Method: http.MethodGet, Path: Prefix + "/app-files", Tags: tags, Summary: "Uploaded installers for devices"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []appfiles.File }, error) {
			if _, err := require(ctx); err != nil {
				return nil, err
			}
			l, err := d.AppFiles.List(ctx)
			return &struct{ Body []appfiles.File }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "upload-app-file", Method: http.MethodPost, Path: Prefix + "/app-files", Tags: tags,
		Summary:       "Upload an installer (.apk, .apks, .apkm, .xapk, .exe, .msi, .msix). Send install_app {source: file, id} to put it on a device",
		DefaultStatus: http.StatusCreated, MaxBodyBytes: appfiles.MaxSize + 1<<20, BodyReadTimeout: -1},
		func(ctx context.Context, in *struct {
			RawBody huma.MultipartFormFiles[appUpload]
		}) (*struct{ Body *appfiles.File }, error) {
			p, err := require(ctx)
			if err != nil {
				return nil, err
			}
			f := in.RawBody.Data()
			defer f.File.Close()
			out, err := d.AppFiles.Add(ctx, f.Name, f.File.Filename, f.Arguments, p.UserID, f.File)
			if err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.uploaded", "app-file/"+out.ID, map[string]string{"name": out.Name, "file": out.FileName})
			return &struct{ Body *appfiles.File }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-app-file", Method: http.MethodDelete, Path: Prefix + "/app-files/{id}", Tags: tags, Summary: "Delete an uploaded installer; devices keep the app", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if _, err := require(ctx); err != nil {
				return nil, err
			}
			if err := d.AppFiles.Delete(ctx, in.ID); err != nil {
				return nil, fail(err)
			}
			d.Audit(ctx, "app_file.deleted", "app-file/"+in.ID, nil)
			return nil, nil
		})
}
