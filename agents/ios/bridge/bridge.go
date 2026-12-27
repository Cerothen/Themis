// Package bridge lets the iPhone and iPad app use the agent that Windows runs (agents/windows/core):
// the rules, the ledger, the server connection, the games and the child's pages. gomobile makes a
// framework of it, so only simple types cross over; anything bigger is JSON.
package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // iOS shows its own list to nobody

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
	"github.com/Cerothen/themis/agents/windows/tiles"
)

// Scheme is what the pages' addresses begin with. The app answers for them through Serve.
const Scheme = "agent"

func init() {
	core.Site = core.Web{Page: Scheme + "://pages", Game: Scheme + "://%s", Frames: Scheme + ":"}
}

// Host is what the agent needs from the app. Calls come from any thread.
type Host interface {
	// Facts are JSON: name, model, version, build, tier, zone, battery and the features that work.
	Facts() string
	// Uptime is in milliseconds since the device started, counting sleep.
	Uptime() int64
	// Open shows one of the pages.
	Open(page string)
	Notify(title, body string)
	Ring(on bool)
	// Store asks whoever uses the device to open an app's page in the App Store, by its number.
	Store(id, name, note string)
	// Around says what is known without searching about these kinds of triggers (a JSON list), as
	// JSON of rules.Surroundings. The first time it may ask whoever holds the device for permission.
	Around(kinds string) string
	// Search looks for Bluetooth devices with one of these names (a JSON list) for a few seconds, or
	// for all with an empty list. The answer is a JSON list of rules.Nearby.
	Search(names string) string
	// Ahead is called with what the rules will say over the next days (core.Ahead) when it changed.
	Ahead(plan string)
	// Ended: this device doesn't belong to a server any more, and nothing is restricted.
	Ended()
}

// Agent is the running agent.
type Agent struct {
	host  Host
	agent *core.Agent
	stop  context.CancelFunc
	ended chan struct{}

	mu     sync.Mutex
	front  bool
	lang   string
	sent   []byte
	looked time.Time
}

// New makes an agent that keeps its files in dir. The version looks like i26.12.221530.
func New(dir, version string, host Host) (*Agent, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	core.Version = version
	b := &Agent{host: host, lang: "en", ended: make(chan struct{})}
	log, _ := core.OpenLog(filepath.Join(dir, "agent.log"), 1<<20)
	b.agent = core.New(dir, &phone{b}, log)
	return b, nil
}

// Start works until Stop.
func (b *Agent) Start() {
	ctx, stop := context.WithCancel(context.Background())
	b.stop = stop
	go func() { b.agent.Run(ctx); close(b.ended) }()
}

// Stop ends the agent and waits until everything is saved.
func (b *Agent) Stop() {
	if b.stop != nil {
		b.stop()
		<-b.ended
	}
}

// Front tells whether the app is on the screen, and the language of the device.
func (b *Agent) Front(on bool, lang string) {
	b.mu.Lock()
	b.front, b.lang = on, lang
	b.mu.Unlock()
	b.agent.Tick()
}

// Enrolled reports whether this device belongs to a server.
func (b *Agent) Enrolled() bool { return b.agent.Enrolled() }

// URL is a page's address for the web view.
func (b *Agent) URL(page string) string { return b.agent.URL(1, page) }

// Sync checks in with the server, for the short time the system gives an app in the background.
func (b *Agent) Sync() { b.agent.Sync() }

// Count takes the time that the system measured while the app didn't run: a JSON list of core.Used.
func (b *Agent) Count(used string) error {
	var list []core.Used
	if err := json.Unmarshal([]byte(used), &list); err != nil {
		return err
	}
	b.agent.Count(list)
	return nil
}

// Plan is what Host.Ahead gets, now.
func (b *Agent) Plan() string {
	out, _ := json.Marshal(b.agent.Ahead())
	return string(out)
}

// Response answers a request of a page or game.
type Response struct {
	Status  int
	Headers string // JSON
	Body    []byte
}

// Serve answers for an address of Scheme. It may take half a minute: pages wait for news that way.
func (b *Agent) Serve(method, address, headers string, body []byte) (*Response, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != Scheme {
		return nil, errors.New("not an address of this app")
	}
	r, err := http.NewRequest(method, address, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var h map[string]string
	if err := json.Unmarshal([]byte(headers), &h); err != nil {
		return nil, err
	}
	for k, v := range h {
		r.Header.Set(k, v)
	}
	// The agent knows its pages and games by the names they have on a computer.
	if r.Host = u.Host + ".localhost:0"; u.Host == "pages" {
		r.Host = "127.0.0.1:0"
	}
	if r.URL.Path == "" {
		r.URL.Path = "/"
	}
	w := &recorder{header: http.Header{}, status: http.StatusOK}
	b.agent.Handler().ServeHTTP(w, r)
	flat := map[string]string{}
	for k, v := range w.header {
		flat[k] = strings.Join(v, ", ")
	}
	out, err := json.Marshal(flat)
	return &Response{w.status, string(out), w.body.Bytes()}, err
}

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *recorder) Header() http.Header         { return w.header }
func (w *recorder) Write(b []byte) (int, error) { return w.body.Write(b) }
func (w *recorder) WriteHeader(status int)      { w.status = status }

// phone is the core.Platform. Only what is in Ahead is put in force by the app; the rest of what a
// computer can do doesn't exist here.
type phone struct{ b *Agent }

type facts struct {
	Name     string   `json:"name"`
	Model    string   `json:"model"`
	Version  string   `json:"version"`
	Build    int      `json:"build"`
	Tier     string   `json:"tier"`
	Zone     string   `json:"zone"`
	Battery  *int     `json:"battery"`
	Features []string `json:"features"`
	Missing  []string `json:"missing"`
}

var errCannot = errors.New("iPhones and iPads don't let an app do this")

func (p *phone) Facts() core.Facts {
	var f facts
	_ = json.Unmarshal([]byte(p.b.host.Facts()), &f)
	out := core.Facts{OS: "ios", Name: f.Name, Model: f.Model, Manufacturer: "Apple", OSVersion: f.Version, Build: f.Build, Tier: f.Tier, Zone: f.Zone, Battery: f.Battery}
	for _, x := range f.Features {
		out.Capabilities = append(out.Capabilities, api.Capability{Feature: x, Available: true})
	}
	for _, x := range f.Missing {
		out.Capabilities = append(out.Capabilities, api.Capability{Feature: x, Reason: "permission_missing"})
	}
	return out
}

func (p *phone) Seat() core.Seat {
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	return core.Seat{Session: 1, Account: "device", Lang: p.b.lang, Locked: !p.b.front, Front: &core.App{App: rules.App{Keys: []string{core.Self}}}}
}

// Apply hands the plan to the app when something in it changed.
func (p *phone) Apply(core.Plan) error {
	b := p.b
	b.mu.Lock()
	soon := time.Since(b.looked) < 2*time.Second
	if !soon {
		b.looked = time.Now()
	}
	b.mu.Unlock()
	if soon {
		return nil
	}
	b.tell()
	return nil
}

func (p *phone) Lift() error {
	p.b.tell()
	return nil
}

func (b *Agent) tell() {
	plan := b.agent.Ahead()
	made := plan.Made
	// The moment itself is no news, unless the days ahead are running out.
	plan.Made = made.Truncate(6 * time.Hour)
	if len(plan.Steps) > 0 {
		plan.Steps[0].At = plan.Made
	}
	key, err := json.Marshal(plan)
	b.mu.Lock()
	if err != nil || bytes.Equal(key, b.sent) {
		b.mu.Unlock()
		return
	}
	b.sent = key
	b.mu.Unlock()
	plan.Made = made
	if len(plan.Steps) > 0 {
		plan.Steps[0].At = made
	}
	out, _ := json.Marshal(plan)
	b.host.Ahead(string(out))
}

func (p *phone) Open(_ core.Seat, page string) error { p.b.host.Open(page); return nil }
func (p *phone) Notify(_ core.Seat, title, body string) {
	p.b.host.Notify(title, body)
}
func (p *phone) Ring(on bool) { p.b.host.Ring(on) }

func (p *phone) Around(kinds []string) (s rules.Surroundings) {
	in, _ := json.Marshal(kinds)
	_ = json.Unmarshal([]byte(p.b.host.Around(string(in))), &s)
	return s
}

// Search goes by name: iOS hides every address.
func (p *phone) Search(wanted []rules.Trigger) []rules.Nearby {
	names := []string{}
	for _, w := range wanted {
		if w.Name != "" {
			names = append(names, w.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	out, _ := p.search(names)
	return out
}

// Networks: iOS tells no app which Wi-Fi networks are around, only the one it is on.
func (p *phone) Networks() []rules.Nearby { return nil }

func (p *phone) Everything() ([]rules.Nearby, error) { return p.search([]string{}) }

func (p *phone) search(names []string) (out []rules.Nearby, err error) {
	in, _ := json.Marshal(names)
	said := p.b.host.Search(string(in))
	if json.Unmarshal([]byte(said), &out) != nil {
		return nil, errors.New("Bluetooth is off, or this app may not use it")
	}
	return out, nil
}

func (p *phone) Remove() error {
	p.b.host.Ended()
	return nil
}

func (p *phone) Users() []api.User                                          { return nil }
func (p *phone) Apps() ([]core.App, error)                                  { return nil, nil }
func (p *phone) Icon(string) []byte                                         { return nil }
func (p *phone) Launch(core.Seat, string) error                             { return errCannot }
func (p *phone) Lock(core.Seat) error                                       { return errCannot }
func (p *phone) SignOut(core.Seat) error                                    { return errCannot }
func (p *phone) Screenshot(core.Seat, core.Picture) ([]byte, error)         { return nil, errCannot }
func (p *phone) View(core.Seat, core.Picture) (tiles.Shot, error)           { return tiles.Shot{}, errCannot }
func (p *phone) Input(core.Seat, json.RawMessage) error                     { return errCannot }
func (p *phone) CreateUser(string) (string, error)                          { return "", errCannot }
func (p *phone) RemoveUser(string) (string, error)                          { return "", errCannot }
func (p *phone) SetPassword(core.Seat, string) error                        { return errCannot }
func (p *phone) Uninstall(string) (string, error)                           { return "", errCannot }
func (p *phone) Packages() (core.Packages, error)                           { return core.Packages{}, errCannot }
func (p *phone) FindPackages(string, string) ([]core.Package, error)        { return nil, errCannot }
func (p *phone) UpdatePackage(string, string, core.Seat) (string, error)    { return "", errCannot }
func (p *phone) UninstallPackage(string, string, core.Seat) (string, error) { return "", errCannot }
func (p *phone) AddManager(string) (string, error)                          { return "", errCannot }
func (p *phone) Shell(int, int, string) (core.Shell, error)                 { return nil, errCannot }

// Install offers an app's page in the App Store: no app may install another.
func (p *phone) Install(in core.Install) (string, error) {
	if in.Source != "appstore" {
		return "", errors.New("an iPhone or iPad installs apps from the App Store only")
	}
	p.b.host.Store(in.ID, in.Name, in.Note)
	return "Asked on the device to open the App Store; someone has to press Get there", nil
}

func (p *phone) Upstreams() []string               { return nil }
func (p *phone) Update(string, *api.Release) error { return errCannot }
func (p *phone) Wipe() error                       { return errCannot }
func (p *phone) Uptime() time.Duration             { return time.Duration(p.b.host.Uptime()) * time.Millisecond }
