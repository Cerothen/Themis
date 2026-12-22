//go:build wine

package win

import (
	"hash/crc32"
	"net"
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/windows"
)

// Wine can't do the pipes that go-winio makes, so a build for trying the program there (tag "wine")
// uses local connections, without checking who calls. Never use such a build on a real computer.
func port(name string) string {
	return "127.0.0.1:" + strconv.Itoa(20000+int(crc32.ChecksumIEEE([]byte(name))%40000))
}

func listenPipe(name, _ string) (net.Listener, error) { return net.Listen("tcp4", port(name)) }

func dialPipe(name string, limit time.Duration) (net.Conn, error) {
	return net.DialTimeout("tcp4", port(name), limit)
}

func callerOf(_ net.Conn, want uint32) (uint32, error) { return want, nil }

// startHelper leaves the start to the test: what a service starts in Wine isn't on the desktop.
func startHelper(_ *host, _ uint32, _, args string) (windows.Handle, uint32, error) {
	return 0, 0, os.WriteFile(`C:\helper.txt`, []byte(args), 0o644)
}
