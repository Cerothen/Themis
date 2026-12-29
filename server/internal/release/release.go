// Package release describes the app release APK the server hands out for enrollment and updates.
package release

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/shogo82148/androidbinary/apk"
)

// Info is what devices and the console need to know about the release.
type Info struct {
	Package     string `json:"package"`
	VersionCode int64  `json:"versionCode"`
	VersionName string `json:"versionName"`
	SHA256      string `json:"sha256" doc:"Hex SHA-256 of the file"`
	Size        int64  `json:"size"`
	MinSDK      int    `json:"minSdk,omitempty"`
	Debug       bool   `json:"debug"`
	Label       string `json:"label,omitempty" doc:"The app's own name"`
}

// Inspect reads an APK's package, version and checksum.
func Inspect(path string) (info *Info, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err := check(f, fi.Size()); err != nil {
		return nil, fmt.Errorf("not an APK: %w", err)
	}
	defer func() { // the library trusts the numbers in the file
		if recover() != nil {
			info, err = nil, errors.New("not an APK: it is damaged")
		}
	}()
	pkg, err := apk.OpenZipReader(f, fi.Size())
	if err != nil {
		return nil, fmt.Errorf("not an APK: %w", err)
	}
	defer pkg.Close()
	m := pkg.Manifest()
	code, err := m.VersionCode.Int32()
	if err != nil {
		return nil, fmt.Errorf("APK has no versionCode: %w", err)
	}
	name, _ := m.VersionName.String()
	minSDK, _ := m.SDK.Min.Int32()
	debug, _ := m.App.Debuggable.Bool()
	label, err := pkg.Label(nil)
	if err != nil {
		label = "" // some apps name themselves in a way this can't read
	}
	h := sha256.New()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return &Info{Package: pkg.PackageName(), VersionCode: int64(code), VersionName: name,
		SHA256: hex.EncodeToString(h.Sum(nil)), Size: fi.Size(), MinSDK: int(minSDK), Debug: debug, Label: label}, nil
}
