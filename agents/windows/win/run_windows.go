package win

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

type bitmapHead struct {
	size                uint32
	w, h                int32
	planes, bits        uint16
	compression, length uint32
	px, py              int32
	used, important     uint32
}

// system32 is a program of Windows, by its full path: a service must not search for one.
func system32(name string) string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		dir = `C:\Windows\System32`
	}
	return filepath.Join(dir, name)
}

func run(limit time.Duration, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	c.Env = append(os.Environ(), env...)
	b, err := c.CombinedOutput()
	out := strings.TrimSpace(string(b))
	if err != nil {
		if len(out) > 400 {
			out = out[:400]
		}
		return out, errors.New(strings.TrimSpace(filepath.Base(name) + ": " + err.Error() + ": " + out))
	}
	return out, nil
}

// powershell runs a script of ours. What comes from outside goes in through the environment
// ($env:THEMIS_ARG), never into the script.
func powershell(limit time.Duration, script, value string) (string, error) {
	return run(limit, []string{"THEMIS_ARG=" + value}, system32(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded("$ProgressPreference='SilentlyContinue'; "+script))
}

// encoded is a script the way -EncodedCommand takes it.
func encoded(script string) string {
	var b []byte
	for _, c := range utf16.Encode([]rune(script)) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return base64.StdEncoding.EncodeToString(b)
}
