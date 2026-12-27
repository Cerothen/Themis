// Package fake is a computer that only exists in memory, for tests and for working on the pages
// without Windows.
package fake

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
	"github.com/Cerothen/themis/agents/windows/tiles"
)

// Two accounts: a parent's and a child's.
const (
	Parent = "S-1-5-21-1-2-3-1001"
	Child  = "S-1-5-21-1-2-3-1002"
)

// Computer implements core.Platform.
type Computer struct {
	mu        sync.Mutex
	seat      core.Seat
	users     []api.User
	apps      []core.App
	began     time.Time
	skipped   time.Duration
	plan      core.Plan
	Zone      string
	Events    []string
	upstreams []string
	awake     bool
	views     int
	screen    tiles.Screen // of a live view
	around    rules.Surroundings
	hidden    []rules.Nearby // found by a search only
	searches  int
	networks  []rules.Nearby // Wi-Fi found by a scan
	scans     int
}

// Program makes an installed program.
func Program(file, label string) core.App {
	return core.App{App: rules.App{Keys: []string{file}, Path: "c:/program files/" + file}, Label: label, Version: "1.0", Launchable: true}
}

// New is a computer with a child in front of it.
func New() *Computer {
	return &Computer{Zone: "America/Toronto", began: time.Now().Add(-time.Hour), seat: core.Seat{Session: 1, Account: Child, Name: "sam", Lang: "en-US"},
		users:     []api.User{{Key: Parent, Name: "Parent", Kind: "admin", Managed: true}, {Key: Child, Name: "sam", Kind: "user", Managed: true}},
		apps:      []core.App{Program("minecraft.exe", "Minecraft"), Program("winword.exe", "Word"), Program("chrome.exe", "Chrome")},
		upstreams: []string{"127.0.0.1:1"}}
}

// Change changes who sits there and what is in front.
func (c *Computer) Change(f func(*core.Seat)) {
	c.mu.Lock()
	f(&c.seat)
	c.mu.Unlock()
}

// Show puts an installed program in front; "" is nothing and core.Self our own pages.
func (c *Computer) Show(id string) {
	c.Change(func(s *core.Seat) {
		s.Front = nil
		if id == core.Self {
			s.Front = &core.App{App: rules.App{Keys: []string{core.Self}}}
		}
		for _, x := range c.apps {
			if x.ID() == id {
				s.Front = &x
			}
		}
	})
}

// Pass lets time pass on the computer's own clock.
func (c *Computer) Pass(d time.Duration) {
	c.mu.Lock()
	c.skipped += d
	c.mu.Unlock()
}

// Plan is the last one applied.
func (c *Computer) Plan() core.Plan {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.plan
}

func (c *Computer) note(what string) error {
	c.mu.Lock()
	c.Events = append(c.Events, what)
	c.mu.Unlock()
	return nil
}

// Awake reports whether the last picture kept the display on.
func (c *Computer) Awake() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.awake
}

// Did reports whether something happened.
func (c *Computer) Did(what string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Contains(c.Events, what)
}

func (c *Computer) Facts() core.Facts {
	return core.Facts{Name: "Family PC", Model: "Test", Manufacturer: "Nobody", OSVersion: "Windows 11 Home 24H2", Build: 26100, Tier: "device_owner", Zone: c.Zone, WebEngine: 140}
}

func (c *Computer) Users() []api.User {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.users)
}

func (c *Computer) Seat() core.Seat {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seat
}

func (c *Computer) Apps() ([]core.App, error) { return c.apps, nil }
func (c *Computer) Icon(string) []byte        { return nil }

func (c *Computer) Apply(p core.Plan) error {
	c.mu.Lock()
	c.plan = p
	c.mu.Unlock()
	return nil
}

func (c *Computer) Lift() error                          { return c.note("lift") }
func (c *Computer) Open(_ core.Seat, page string) error  { return c.note("open " + page) }
func (c *Computer) Launch(_ core.Seat, app string) error { c.Show(app); return c.note("launch " + app) }
func (c *Computer) Notify(_ core.Seat, title, body string) {
	_ = c.note("notify " + title + "|" + body)
}
func (c *Computer) Lock(core.Seat) error                       { return c.note("lock") }
func (c *Computer) SignOut(core.Seat) error                    { return c.note("signout") }
func (c *Computer) Input(_ core.Seat, e json.RawMessage) error { return c.note("input " + string(e)) }

func (c *Computer) Screenshot(_ core.Seat, p core.Picture) ([]byte, error) {
	c.mu.Lock()
	c.awake = p.Awake
	c.mu.Unlock()
	m := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(m, m.Bounds(), image.NewUniform(color.RGBA{40, 90, 160, 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	err := jpeg.Encode(&b, m, nil)
	return b.Bytes(), err
}

// View is a screen on which a box in one corner is another colour every time.
func (c *Computer) View(_ core.Seat, p core.Picture) (tiles.Shot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awake = p.Awake
	c.views++
	m := image.NewRGBA(image.Rect(0, 0, 640, 360))
	draw.Draw(m, m.Bounds(), image.NewUniform(color.RGBA{40, 90, 160, 255}), image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(600, 300, 640, 360), image.NewUniform(color.RGBA{250, 220, uint8(c.views % 2 * 200), 255}), image.Point{}, draw.Src)
	return c.screen.Next(m, p.Base, p.Parts, p.Quality)
}

// Sound is a tenth of a second that isn't silent.
func (c *Computer) Sound(core.Seat) ([]byte, error) {
	return bytes.Repeat([]byte{0, 16, 0, 240}, core.SoundRate/20), nil
}

func (c *Computer) SetVolume(_ core.Seat, percent int) (string, error) {
	return "Volume at " + strconv.Itoa(percent) + " % on speakers", c.note("volume " + strconv.Itoa(percent))
}

// Surround sets what is around the computer, and what only a search finds.
func (c *Computer) Surround(s rules.Surroundings, hidden ...rules.Nearby) {
	c.mu.Lock()
	c.around, c.hidden = s, hidden
	c.mu.Unlock()
}

func (c *Computer) Around([]string) rules.Surroundings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.around
}

func (c *Computer) Search([]rules.Trigger) []rules.Nearby {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.searches++
	return c.hidden
}

// Networks implements core.Senser.
func (c *Computer) Networks() []rules.Nearby {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scans++
	return c.networks
}

// InRange sets the Wi-Fi networks that a scan finds.
func (c *Computer) InRange(networks ...rules.Nearby) {
	c.mu.Lock()
	c.networks = networks
	c.mu.Unlock()
}

// Scans is how often Networks ran.
func (c *Computer) Scans() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.scans
}

// Searches is how often Search ran.
func (c *Computer) Searches() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.searches
}

func (c *Computer) Everything() ([]rules.Nearby, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append(slices.Clone(c.around.Connected), c.hidden...), nil
}

func (c *Computer) Ring(on bool) {
	if on {
		_ = c.note("ring")
	}
}

func (c *Computer) CreateUser(name string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.users = append(c.users, api.User{Key: "S-1-5-21-1-2-3-2001", Name: name, Kind: "user", Managed: true})
	return "Added " + name + ".", nil
}

func (c *Computer) RemoveUser(key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(c.users)
	if c.users = slices.DeleteFunc(c.users, func(u api.User) bool { return u.Key == key }); len(c.users) == n {
		return "", errors.New("no such account")
	}
	return "Removed.", nil
}

func (c *Computer) SetPassword(_ core.Seat, p string) error { return c.note("password " + p) }
func (c *Computer) Uninstall(app string) (string, error) {
	return "Removed.", c.note("uninstall " + app)
}

func (c *Computer) Install(in core.Install) (string, error) {
	what := in.Source + " " + in.ID
	if in.Path != "" {
		b, err := os.ReadFile(in.Path)
		if err != nil {
			return "", err
		}
		what = "file " + filepath.Base(in.Path) + " " + in.Arguments + " " + string(b)
	}
	return "Installed " + in.Name, c.note("install " + what)
}

func (c *Computer) Packages() (core.Packages, error) {
	return core.Packages{Managers: []core.Manager{{ID: "winget", Installed: true}, {ID: "chocolatey"}, {ID: "unigetui"}},
		Packages: []core.Package{{Manager: "winget", ID: "Git.Git", Name: "Git", Version: "2.40", Available: "2.47"},
			{Manager: "manual", ID: `ARP\Paint_is1`, Name: "Paint", Version: "1.0", Apps: []string{"paint.exe"}}}}, nil
}

func (c *Computer) FindPackages(manager, query string) ([]core.Package, error) {
	return []core.Package{{Manager: manager, ID: "Found." + query, Name: query}}, nil
}

func (c *Computer) UpdatePackage(manager, id string, _ core.Seat) (string, error) {
	return "Updated.", c.note("update " + manager + " " + id)
}

func (c *Computer) UninstallPackage(manager, id string, _ core.Seat) (string, error) {
	return "Removed.", c.note("remove " + manager + " " + id)
}

func (c *Computer) AddManager(manager string) (string, error) {
	return "Installed.", c.note("add " + manager)
}

// echo is a shell that says back what it is told, until it hears "exit".
type echo struct {
	*io.PipeReader
	w *io.PipeWriter
}

func (e echo) Write(b []byte) (int, error) {
	if strings.HasPrefix(string(b), "exit") {
		return len(b), e.w.Close()
	}
	return e.w.Write(append([]byte("said "), b...))
}
func (e echo) Close() error { _ = e.w.Close(); return e.PipeReader.Close() }
func (e echo) Resize(cols, rows int) error {
	_, err := fmt.Fprintf(e.w, "%dx%d", cols, rows)
	return err
}
func (e echo) Line() bool { return true }

func (c *Computer) Shell(cols, rows int, prompt string) (core.Shell, error) {
	r, w := io.Pipe()
	go func() { _, _ = io.WriteString(w, prompt+" # ") }()
	return echo{r, w}, nil
}

func (c *Computer) Upstreams() []string                      { return c.upstreams }
func (c *Computer) Update(file string, r *api.Release) error { return c.note("update " + r.Version) }
func (c *Computer) Remove() error                            { return c.note("remove") }
func (c *Computer) Wipe() error                              { return c.note("wipe") }

func (c *Computer) Uptime() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.began) + c.skipped
}
