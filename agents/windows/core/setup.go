package core

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/Cerothen/themis/agents/windows/api"
)

// Marker is how a server finds the version in this program (server/internal/exestamp).
var Marker = "themis-agent-version:" + Version + "\x00"

// Settings are how a computer finds its server the first time. The server puts them into the
// program it hands out; they can also be typed in.
type Settings struct {
	Server  string `json:"server"`
	Token   string `json:"token"`
	CA      string `json:"ca"`
	TLS     string `json:"tls"`
	AnyCert bool   `json:"anyCert"`
}

const (
	settingsMagic = "THEMIS-SETTINGS1"
	settingsBlock = 4096
)

// BuiltIn reads the settings in a program file, or returns nil. They sit at its end, before the
// signature.
func BuiltIn(file string) (*Settings, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	head := make([]byte, 4096)
	if n, _ := f.ReadAt(head, 0); n < 0x40 {
		return nil, nil
	}
	if h := int(binary.LittleEndian.Uint32(head[0x3c:])) + 24; h > 24 && h+184 < len(head) {
		at := h + 112 + 4*8 // 64-bit programs
		if binary.LittleEndian.Uint16(head[h:]) == 0x10b {
			at = h + 96 + 4*8
		}
		if start := int64(binary.LittleEndian.Uint32(head[at:])); start > 0 && start < end {
			end = start
		}
	}
	b := make([]byte, settingsBlock)
	if end < settingsBlock {
		return nil, nil
	}
	if _, err := f.ReadAt(b, end-settingsBlock); err != nil {
		return nil, err
	}
	body, ok := bytes.CutPrefix(b, []byte(settingsMagic))
	if !ok {
		return nil, nil
	}
	return ParseSettings(bytes.TrimRight(body, "\x00"))
}

// ParseSettings reads what the web app shows as a code, or the built-in settings.
func ParseSettings(b []byte) (*Settings, error) {
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, s.check()
}

func (s *Settings) check() error {
	s.Server, s.Token = strings.TrimRight(strings.TrimSpace(s.Server), "/"), strings.TrimSpace(s.Token)
	if s.Server != "" && !strings.Contains(s.Server, "://") {
		s.Server = "https://" + s.Server
	}
	u, err := url.Parse(s.Server)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || s.Token == "" {
		return errors.New("an address and a code are needed")
	}
	s.CA = strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(s.CA))
	return nil
}

// Use keeps where the server is and the ticket to enrol with; the main loop does the rest, now
// or once the server can be reached.
func (a *Agent) Use(s Settings) error {
	if err := s.check(); err != nil {
		return err
	}
	l := api.Link{URL: s.Server, CA: s.CA, TLS: strings.ToLower(s.TLS), AnyCert: s.AnyCert}
	a.mu.Lock()
	a.s.Link, a.s.Ticket, a.link, a.dirty = l, s.Token, "connecting", true
	a.mu.Unlock()
	a.Client.Use(l)
	a.save(true)
	poke(a.due)
	return nil
}
