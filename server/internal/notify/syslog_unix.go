//go:build !windows && !plan9

package notify

import (
	"log/syslog"

	lib "github.com/nikoksr/notify"
	syslogsvc "github.com/nikoksr/notify/service/syslog"
)

func syslogSender(c Config) (lib.Notifier, error) {
	tag := c["tag"]
	if tag == "" {
		tag = "themis"
	}
	if c["address"] != "" {
		network := c["network"]
		if network == "" {
			network = "udp"
		}
		return syslogsvc.NewFromDial(network, c["address"], syslog.LOG_NOTICE|syslog.LOG_USER, tag)
	}
	return syslogsvc.New(syslog.LOG_NOTICE|syslog.LOG_USER, tag)
}
