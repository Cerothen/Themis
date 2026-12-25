package win

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// guarded reports whether only Windows and administrators can change this file or folder.
func guarded(path string) bool {
	yes, known := childCanChange(path)
	return known && !yes
}

func childCanChange(path string) (yes, known bool) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, false
	}
	var admins map[string]bool
	return open(sd.String(), func(sid string) bool {
		if admins == nil {
			admins = members(administrators)
		}
		return admins[sid]
	}), true
}

// guardedProgram also looks at the folder, from which a program loads its libraries.
func guardedProgram(file string) bool { return guarded(file) && guarded(filepath.Dir(file)) }

// mayStart refuses a command line of an installed program that a child could have changed.
func mayStart(line string) error {
	line, err := registry.ExpandString(line)
	if err != nil {
		return err
	}
	file := starts(line)
	if !strings.ContainsAny(file, `\/`) && strings.EqualFold(strings.TrimSuffix(strings.ToLower(file), ".exe"), "msiexec") {
		return nil
	}
	if !onDrive(file) || !guardedProgram(file) {
		return errors.New("every account on this computer can change its uninstaller, so it isn't started with full rights; remove it on the computer, under Installed apps")
	}
	return nil
}

// small reads a file that a child may have made, which must not fill the memory.
func small(file string, most int64) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, errors.Join(err, errors.New("not a file"))
	}
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New("too large")
	}
	return b, err
}
