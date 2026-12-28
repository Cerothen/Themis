// Package core is the agent without Windows in it: it keeps the rules, counts time, talks to the
// server, runs commands and games, and serves the child's pages. What it needs from the system
// goes through Platform, so all of it runs and is tested on any computer.
package core

import (
	"encoding/json"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
	"github.com/Cerothen/themis/agents/windows/tiles"
)

// App is a program or Store app, as the rules see it and with what people call it.
type App struct {
	rules.App
	Label      string
	Version    string
	Launchable bool // in the Start menu
}

// Seat is the Windows session in front of the screen.
type Seat struct {
	Session uint32
	Account string // the account's SID; empty when nobody is signed in to Windows
	Name    string
	Lang    string        // the account's language, such as "de-AT"
	Locked  bool          // or the sign-in screen
	Idle    time.Duration // without anybody there; 0 while a film plays
	// ScreenTimeout is after how long without use Windows turns the screen off; 0 for never or unknown.
	ScreenTimeout time.Duration
	Front         *App // the app in front; Self for our own pages
	URL           string
	Browser       string
	// Headphones are what the computer plays to; known while there is a limit.
	Headphones bool
}

// Active reports whether somebody can use the computer in this seat now.
func (s Seat) Active() bool { return s.Account != "" && !s.Locked }

// Self is the id of our own pages as an app.
const Self = "themis"

// Facts are what check-ins say about the computer. They can change while the agent runs.
type Facts struct {
	OS                                   string // as the server names it; windows when empty
	Name, Model, Manufacturer, OSVersion string
	Build                                int
	Tier                                 string
	Zone                                 string // IANA name
	Battery                              *int
	WebEngine                            int
	SignedBy                             string
	Capabilities                         []api.Capability
}

// Plan is what should be in force now. Applying the same plan again must be cheap.
type Plan struct {
	Seat Seat
	// Rules are the settings in force, or nil when nothing is restricted.
	Rules *rules.Child
	// Block reports whether a program must not run at all now.
	Block func(rules.App) bool
	// Shut reports whether a program's time is up or hasn't come, so that it may be suspended; nil when
	// that goes for none. One that must not run at all is Block's.
	Shut func(rules.App) bool
	// Suspend: what is Shut has had its time to save and is suspended now. What was suspended stays so
	// for as long as it is Shut.
	Suspend bool
	// Cover is why the full-screen page is up; empty when it isn't.
	Cover string
	// Note is what a parent is doing on the device now, told for as long as it lasts.
	Note string
	// Playing: a game that earns time is on that page, which keeps covering the screen.
	Playing bool
	// Last are the child's last minutes, which a small bar counts down; nil when there are more.
	Last *Last
	// Volume is how loud the computer may get; nil without a limit.
	Volume *rules.Volume
	// Radios says whether Wi-Fi and Bluetooth stay on or off.
	Radios rules.Radios
	// ScreenOff: nobody has used the computer for as long as the rules allow the screen to stay on.
	ScreenOff bool
	// Filter: DNS goes through this agent.
	Filter bool
	// WireGuard is the tunnel's configuration, when the rules want one.
	WireGuard string
	// Installing lets new programs be installed for now.
	Installing bool
}

// Last is what is left of the last minutes. It stands still while what is in front doesn't use time.
type Last struct {
	Look    rules.Look `json:"look"`
	Seconds int64      `json:"seconds"`
	Runs    bool       `json:"runs"`
}

// Platform is what the agent needs from the system. Calls may come from several goroutines.
type Platform interface {
	Facts() Facts
	Users() []api.User
	Seat() Seat
	Apps() ([]App, error)
	Icon(id string) []byte
	Apply(Plan) error
	// Lift ends every restriction this agent placed.
	Lift() error

	Open(s Seat, page string) error // one of our own pages
	Launch(s Seat, app string) error
	Notify(s Seat, title, body string)
	Lock(s Seat) error
	SignOut(s Seat) error

	Screenshot(s Seat, p Picture) ([]byte, error)
	// View is the next picture of a live view, or what changed since the one with number p.Base.
	View(s Seat, p Picture) (tiles.Shot, error)
	Input(s Seat, event json.RawMessage) error
	Ring(on bool)

	CreateUser(name string) (string, error)
	RemoveUser(key string) (string, error)
	SetPassword(s Seat, password string) error
	Uninstall(app string) (string, error)
	Installer
	Shell(cols, rows int, prompt string) (Shell, error)

	// Upstreams are the DNS servers of the current networks.
	Upstreams() []string
	// Update installs a newer version of this program and ends it.
	Update(file string, r *api.Release) error
	// Remove takes the agent off the computer and ends it.
	Remove() error
	Wipe() error
	Uptime() time.Duration
}

// Player is a Platform whose volume can be set, in percent, within what the last Plan allows. It
// returns what came of it, in words.
type Player interface {
	SetVolume(s Seat, percent int) (string, error)
}

// Listener is a Platform that can also give what the computer plays; never the microphone.
type Listener interface {
	// Sound returns what was played since it was last asked, as one channel of 16-bit samples, lowest
	// byte first, SoundRate a second. The first call starts it; it ends by itself soon after the last.
	Sound(s Seat) ([]byte, error)
}

// Senser is a Platform that notices what is around it, for policies with triggers.
type Senser interface {
	// Around is what is known without searching about these kinds of triggers. It is asked every few
	// seconds while a policy needs it.
	Around(kinds []string) rules.Surroundings
	// Search looks for the Bluetooth devices that wanted names, for a few seconds or until one is found.
	Search(wanted []rules.Trigger) []rules.Nearby
	// Networks looks for the Wi-Fi networks in range, one entry for each router, for a few seconds.
	Networks() []rules.Nearby
	// Everything lists all Bluetooth devices around, which takes a little longer.
	Everything() ([]rules.Nearby, error)
}

// SoundRate is how many samples a second of a live view's sound has.
const SoundRate = 24000

// Picture says how to take a picture of the screen, as JPEG.
type Picture struct {
	Width, Quality int  // at most this wide; quality is 1 to 100
	Live           bool // one of many
	Awake          bool // the display is turned on and kept on
	// For a live view: the number of the picture that the server has, 0 for none, and whether the server
	// takes only what changed since.
	Base  uint64
	Parts bool
}
