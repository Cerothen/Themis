//go:build windows || plan9

package notify

import (
	"errors"

	lib "github.com/nikoksr/notify"
)

func syslogSender(Config) (lib.Notifier, error) {
	return nil, errors.New("syslog is not available on this server's operating system")
}
