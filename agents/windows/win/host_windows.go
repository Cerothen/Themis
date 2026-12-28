package win

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/google/uuid"
	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
	"github.com/Cerothen/themis/agents/windows/tiles"
)

// host is core.Platform on a real computer, inside the service.
type host struct {
	dir      string // our own folder
	self     string
	log      *slog.Logger
	programs *programs
	web      *web
	still    *suspender
	// Set once the agent exists.
	url       func(session uint32, page string) string
	blocked   func(core.App)
	filterErr func() error
	exit      func(code int) // ends the service

	mu      sync.Mutex
	plan    *core.Plan
	helpers map[uint32]*attached // by session

	secureMu sync.Mutex
	secured  map[uint32]*secured // by session

	users    map[uint32]account
	covering time.Time     // since when the cover is wanted but not seen
	offAfter time.Duration // until the display goes off by itself, as of timeAt
	timeAt   time.Time

	uniget uniget

	scans sync.Mutex // one search for Bluetooth LE devices at a time
}

var (
	_ core.Platform = (*host)(nil)
	_ core.Senser   = (*host)(nil)
)

type account struct{ sid, name string }

func newHost(dir, self string, log *slog.Logger) *host {
	return &host{dir: dir, self: self, log: log, programs: newPrograms(self), web: newWeb(dir, log), still: newSuspender(dir, log), helpers: map[uint32]*attached{}, users: map[uint32]account{}}
}

// --- The session in front ------------------------------------------------------------------------

func sessionInfo(session uint32, class uintptr) []byte {
	var p unsafe.Pointer
	var n uint32
	if call(wtsapi32.NewProc("WTSQuerySessionInformationW"), 0, uintptr(session), class, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n))) == 0 || p == nil {
		return nil
	}
	defer windows.WTSFreeMemory(uintptr(p))
	return append([]byte(nil), unsafe.Slice((*byte)(p), n)...)
}

// frontSession is the session somebody sits at: the one on the computer's own screen, or a remote one.
func frontSession() (id uint32, ok bool) {
	var list *windows.WTS_SESSION_INFO
	var n uint32
	if windows.WTSEnumerateSessions(0, 0, 1, &list, &n) != nil {
		return 0, false
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(list)))
	console := windows.WTSGetActiveConsoleSessionId()
	for _, s := range unsafe.Slice(list, n) {
		if s.State == windows.WTSActive && s.SessionID != 0 && (!ok || s.SessionID == console) {
			id, ok = s.SessionID, true
		}
	}
	return id, ok
}

// who is signed in to a session.
func (h *host) who(session uint32) (account, bool) {
	name := ""
	if b := sessionInfo(session, 5); len(b) >= 2 { // the user's name
		name = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
	}
	if name == "" {
		h.mu.Lock()
		delete(h.users, session)
		h.mu.Unlock()
		return account{}, false
	}
	h.mu.Lock()
	a, ok := h.users[session]
	h.mu.Unlock()
	if ok && a.name == name {
		return a, true
	}
	var t windows.Token
	if windows.WTSQueryUserToken(session, &t) != nil {
		return account{}, false
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return account{}, false
	}
	a = account{u.User.Sid.String(), name}
	h.mu.Lock()
	h.users[session] = a
	h.mu.Unlock()
	return a, true
}

func locked(session uint32) bool {
	b := sessionInfo(session, 25) // WTSSessionInfoEx; its flags are 0 while the screen is locked
	return len(b) >= 20 && *(*uint32)(unsafe.Pointer(&b[0])) == 1 && *(*int32)(unsafe.Pointer(&b[16])) == 0
}

func (h *host) Seat() core.Seat {
	id, ok := frontSession()
	if !ok {
		return core.Seat{}
	}
	a, ok := h.who(id)
	if !ok {
		return core.Seat{Session: id, Locked: true}
	}
	s := core.Seat{Session: id, Account: a.sid, Name: a.name, Locked: locked(id)}
	at := h.helper(id, a)
	if at == nil {
		return s
	}
	at.mu.Lock()
	r, seen := at.last, time.Since(at.at) < 5*time.Second
	at.mu.Unlock()
	s.Lang, s.Headphones = r.Lang, r.Worn
	if !seen {
		return s
	}
	s.Idle, s.ScreenTimeout = time.Duration(r.Idle)*time.Millisecond, h.screenTime()
	switch {
	case r.Own:
		s.Front = &core.App{App: rules.App{Keys: []string{core.Self}}}
	case r.PID != 0:
		if x, user, err := h.programs.running(r.PID); err == nil && (user == a.sid || x.System) {
			s.Front, s.URL, s.Browser = &x, r.URL, browsers[base(x.Path)]
			if r.URL == "" {
				s.Browser = ""
			}
		}
	}
	return s
}

// --- Helpers --------------------------------------------------------------------------------------------

// attached is a helper and the pipe to it.
type attached struct {
	account account
	started time.Time
	process windows.Handle
	wire    *wire // nil until it called

	mu    sync.Mutex
	last  report
	at    time.Time
	cover string        // what it was told to cover the screen for
	note  string        // what its icon beside the clock was told to say
	dark  bool          // it was told to turn the screen off, and nobody came since
	left  *core.Last    // what its bar with the last minutes was told to show
	quiet *rules.Volume // how loud it was told the computer may get
	still []uint32      // the suspended programs it was told about
	noWeb bool
}

// helper is the one in a session, started when there is none. It is nil while it starts.
func (h *host) helper(session uint32, a account) *attached {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := h.helpers[session]
	if at != nil && at.account == a {
		dead := at.process != 0 && ended(at.process)
		if at.wire != nil {
			select {
			case <-at.wire.gone:
				dead = true
			default:
				return at
			}
		}
		if !dead && time.Since(at.started) < 20*time.Second || time.Since(at.started) < 2*time.Second {
			return nil
		}
	}
	for id, x := range h.helpers { // of sessions that ended, and the one to replace
		if id == session || x.process != 0 && ended(x.process) {
			h.end(x)
			delete(h.helpers, id)
		}
	}
	at = &attached{account: a, started: time.Now()}
	h.helpers[session] = at
	go func() {
		if err := h.attach(session, at); err != nil {
			h.log.Warn("the helper didn't start", "account", a.name, "err", err)
		}
	}()
	return nil
}

func ended(p windows.Handle) bool {
	r, _ := windows.WaitForSingleObject(p, 0)
	return r == windows.WAIT_OBJECT_0
}

func (h *host) end(at *attached) {
	if at.wire != nil {
		at.wire.close()
	}
	if at.process != 0 {
		_ = windows.TerminateProcess(at.process, 0)
		_ = windows.CloseHandle(at.process)
		at.process = 0
	}
}

// attach starts a helper in a session and waits for it at a pipe that only this account can open.
func (h *host) attach(session uint32, at *attached) error {
	var id [16]byte = uuid.New()
	pipe := fmt.Sprintf(`\\.\pipe\themis-%x`, id)
	l, err := listenPipe(pipe, "D:P(A;;GA;;;SY)(A;;GRGW;;;"+at.account.sid+")")
	if err != nil {
		return err
	}
	defer l.Close()
	process, pid, err := startHelper(h, session, at.account.sid, `helper `+pipe)
	if err != nil {
		return err
	}
	h.mu.Lock()
	at.process = process
	h.mu.Unlock()
	t := time.AfterFunc(15*time.Second, func() { _ = l.Close() })
	defer t.Stop()
	for {
		c, err := l.Accept()
		if err != nil {
			return errors.New("it didn't answer")
		}
		if caller, err := callerOf(c, pid); err != nil || caller != pid {
			_ = c.Close() // somebody else in the same account
			h.log.Warn("another program called at the helper's pipe", "pid", caller, "helper", pid, "err", err)
			continue
		}
		w := newWire(c, func(kind string, data json.RawMessage) (any, error) { return nil, h.heard(session, at, kind, data) })
		h.mu.Lock()
		at.wire = w
		h.mu.Unlock()
		go w.listen()
		return nil
	}
}

func (h *host) heard(session uint32, at *attached, kind string, data json.RawMessage) error {
	switch kind {
	case "seen":
		var r report
		if err := json.Unmarshal(data, &r); err != nil {
			return err
		}
		at.mu.Lock()
		at.last, at.at = r, time.Now()
		at.mu.Unlock()
	case "leaving": // Windows signs the account out, or shuts down
		h.still.leave(at.account.sid)
	case "home":
		return h.Open(core.Seat{Session: session}, "home")
	case "noruntime":
		at.mu.Lock()
		at.noWeb = true
		at.mu.Unlock()
		h.log.Error("the pages can't be shown: the WebView2 runtime is missing")
	case "noweb":
		at.mu.Lock()
		at.noWeb = true
		at.mu.Unlock()
		h.log.Error("the pages can't be shown", "err", string(data), "loose", exists(h.loose()))
		if !exists(h.loose()) {
			// The browser may insist on more access to the helper than it gets. Without the pages
			// nothing works, and a helper that is ended comes back.
			_ = os.WriteFile(h.loose(), nil, 0o600)
			at.wire.close()
		}
	}
	return nil
}

func (h *host) loose() string { return filepath.Join(h.dir, "loose") }

// startIn runs this program in a session as the user who is signed in there. The account itself
// may only wait for the process to end; it can't end it or read its memory. When the web view
// didn't start that way, the account may also share handles with it.
func (h *host) startIn(session uint32, sid, args string) (process windows.Handle, pid uint32, err error) {
	var t windows.Token
	if err := windows.WTSQueryUserToken(session, &t); err != nil {
		return 0, 0, err
	}
	defer t.Close()
	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, t, false); err != nil {
		return 0, 0, err
	}
	defer windows.DestroyEnvironmentBlock(env)
	rights := "0x101000"
	if exists(h.loose()) {
		rights = "0x101440"
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;" + rights + ";;;" + sid + ")(A;;RC;;;OW)")
	if err != nil {
		return 0, 0, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	si := &windows.StartupInfo{Desktop: ptr(`winsta0\default`)}
	si.Cb = uint32(unsafe.Sizeof(*si))
	var pi windows.ProcessInformation
	line := ptr(`"` + h.self + `" ` + args)
	if err := windows.CreateProcessAsUser(t, ptr(h.self), line, sa, sa, false, windows.CREATE_UNICODE_ENVIRONMENT|windows.CREATE_NEW_PROCESS_GROUP, env, ptr(filepath.Dir(h.self)), si, &pi); err != nil {
		return 0, 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	return pi.Process, pi.ProcessId, nil
}

// reach is the pipe to the helper of a seat.
func (h *host) reach(session uint32) (*attached, *wire, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if at := h.helpers[session]; at != nil && at.wire != nil {
		return at, at.wire, nil
	}
	return nil, nil, errors.New("nobody is signed in to Windows")
}

func (h *host) ask(s core.Seat, kind string, data, out any) error {
	_, w, err := h.reach(s.Session)
	if err != nil {
		return err
	}
	return w.ask(kind, data, out, 30*time.Second)
}

// detach ends all helpers, which takes the pages off the screens.
func (h *host) detach() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, at := range h.helpers {
		h.end(at)
		delete(h.helpers, id)
	}
}

// --- Rules -------------------------------------------------------------------------------------------------

func (h *host) Apply(p core.Plan) error {
	h.mu.Lock()
	h.plan = &p
	h.mu.Unlock()
	h.web.want(p)
	h.still.allow(&p) // before the page goes away
	return h.screen(p)
}

// coverText stands on the screen until the page is there, and instead of it when it can't be shown.
var coverText = map[string]string{
	"en": "The computer can't be used right now.",
	"fr": "L’ordinateur ne peut pas être utilisé en ce moment.",
	"de": "Der Computer kann gerade nicht benutzt werden.",
	"it": "In questo momento il computer non si può usare.",
}

// screen covers the screen or gives it back.
func (h *host) screen(p core.Plan) error {
	if !p.Seat.Active() {
		h.mu.Lock()
		h.covering = time.Time{}
		h.mu.Unlock()
		return nil
	}
	want := p.Cover
	if want == "" && p.Playing {
		want = "playing"
	}
	h.loudness(p.Seat.Session, p.Volume)
	at, w, err := h.reach(p.Seat.Session)
	if err == nil {
		at.mu.Lock()
		was := at.cover
		at.cover = want
		note := at.note
		at.note = p.Note
		dark := p.ScreenOff && !at.dark
		at.dark = p.ScreenOff
		left := at.left
		at.left = p.Last
		covered := at.last.Covered && time.Since(at.at) < 5*time.Second
		at.mu.Unlock()
		if note != p.Note {
			_ = w.tell("status", p.Note)
		}
		if dark {
			h.log.Info("nobody is there, turning the screen off")
			_ = w.tell("dark", nil)
		}
		if left != nil || p.Last != nil {
			_ = w.tell("last", p.Last)
		}
		switch {
		case want != "" && was == "":
			text := coverText[strings.ToLower(p.Seat.Lang + "  ")[:2]]
			if text == "" {
				text = coverText["en"]
			}
			err = w.tell("show", showPage{URL: h.url(p.Seat.Session, "home"), Text: text, Cover: true})
		case want == "" && was != "":
			err = w.tell("uncover", nil)
		}
		if covered || want == "" {
			h.mu.Lock()
			h.covering = time.Time{}
			h.mu.Unlock()
			return err
		}
	}
	if want == "" {
		return nil // nothing to cover; the helper comes by itself
	}
	h.mu.Lock()
	if h.covering.IsZero() {
		h.covering = time.Now()
	}
	late := time.Since(h.covering) > 20*time.Second
	if late {
		h.covering = time.Time{}
	}
	h.mu.Unlock()
	if late {
		// Something keeps the page away, so back to the sign-in screen. Programs stay open.
		h.log.Warn("the full-screen page doesn't show; locking the computer", "err", err)
		return disconnect(p.Seat.Session)
	}
	return nil
}

// screenTime is the time until the display goes off by itself, looked up now and then.
func (h *host) screenTime() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Since(h.timeAt) > 20*time.Second {
		h.offAfter, h.timeAt = screenTimeout(), time.Now()
	}
	return h.offAfter
}

// loudness tells the helper in front how loud the computer may get. The volume belongs to the whole
// computer, so the others leave it alone. A locked one keeps its limit, as its music plays on.
func (h *host) loudness(session uint32, v *rules.Volume) {
	todo := map[*wire]*rules.Volume{}
	h.mu.Lock()
	for id, at := range h.helpers {
		if at.wire == nil {
			continue
		}
		want := v
		if id != session {
			want = nil
		}
		at.mu.Lock()
		was := at.quiet
		at.quiet = want
		at.mu.Unlock()
		if (was == nil) != (want == nil) || was != nil && *was != *want {
			todo[at.wire] = want
		}
	}
	h.mu.Unlock()
	for w, want := range todo {
		_ = w.tell("volume", want)
	}
}

func disconnect(session uint32) error {
	if call(wtsapi32.NewProc("WTSDisconnectSession"), 0, uintptr(session), 0) == 0 {
		return errors.New("Windows didn't lock")
	}
	return nil
}

func (h *host) Lift() error {
	h.mu.Lock()
	h.plan = nil
	var covered []*attached
	for _, at := range h.helpers {
		covered = append(covered, at)
	}
	h.mu.Unlock()
	h.still.wakeAll("")
	h.loudness(0, nil)
	for _, at := range covered {
		at.mu.Lock()
		was, left := at.cover, at.left
		at.cover, at.left = "", nil
		at.mu.Unlock()
		if left != nil && at.wire != nil {
			_ = at.wire.tell("last", nil)
		}
		if was != "" && at.wire != nil {
			_ = at.wire.tell("uncover", nil)
		}
	}
	return h.web.lift()
}

// --- On the screen ----------------------------------------------------------------------------------------------

func (h *host) Open(s core.Seat, page string) error {
	at, w, err := h.reach(s.Session)
	if err != nil {
		return err
	}
	at.mu.Lock()
	noWeb, covered := at.noWeb, at.cover != ""
	at.mu.Unlock()
	if noWeb {
		return errors.New("the WebView2 runtime is missing")
	}
	if covered {
		return nil // the page on the cover shows everything by itself
	}
	h.log.Debug("page", "page", page)
	return w.tell("show", showPage{URL: h.url(s.Session, page)})
}

func (h *host) Launch(s core.Seat, app string) error {
	l, ok := h.programs.launch(app)
	if !ok {
		return errors.New("this program isn't in the Start menu")
	}
	return h.ask(s, "launch", l, nil)
}

func (h *host) Notify(s core.Seat, title, body string) {
	if _, w, err := h.reach(s.Session); err == nil {
		_ = w.tell("notify", notice{title, body})
	}
}

func (h *host) Lock(s core.Seat) error {
	if s.Account == "" || s.Locked {
		return nil
	}
	if h.ask(s, "lock", nil, nil) == nil {
		return nil
	}
	return disconnect(s.Session)
}

func (h *host) SignOut(s core.Seat) error {
	h.still.leave(s.Account)
	if call(wtsapi32.NewProc("WTSLogoffSession"), 0, uintptr(s.Session), 0) == 0 {
		return errors.New("Windows didn't sign out")
	}
	return nil
}

func (h *host) Screenshot(s core.Seat, p core.Picture) (b []byte, err error) {
	if s.Locked {
		return nil, errors.New("the screen is locked")
	}
	return b, h.see(s, "shot", p, &b)
}

// View implements core.Platform.
func (h *host) View(s core.Seat, p core.Picture) (shot tiles.Shot, err error) {
	if s.Locked {
		return shot, errors.New("the screen is locked")
	}
	return shot, h.see(s, "view", p, &shot)
}

// Sound comes from the helper: the service itself hears nothing of an account's programs.
func (h *host) Sound(s core.Seat) (b []byte, err error) {
	return b, h.ask(s, "sound", nil, &b)
}

func (h *host) Input(s core.Seat, event json.RawMessage) error {
	var i input
	if err := json.Unmarshal(event, &i); err != nil {
		return err
	}
	if i.Kind == "key" && attention(i.Key, i.Mods) {
		return sendAttention()
	}
	return h.see(s, "input", event, nil)
}

// SetVolume implements core.Player.
func (h *host) SetVolume(s core.Seat, percent int) (out string, err error) {
	return out, h.ask(s, "loudness", percent, &out)
}

type ringing struct {
	On   bool `json:"on"`
	Loud bool `json:"loud"` // at full volume; one account does that for the whole computer
}

// Ring plays in every signed-in account, because it isn't known who hears it.
func (h *host) Ring(on bool) {
	front, _ := frontSession()
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, at := range h.helpers {
		if at.wire != nil {
			go func() { _ = at.wire.tell("ring", ringing{on, id == front}) }()
		}
	}
}

// --- Programs -----------------------------------------------------------------------------------------------------

func (h *host) Apps() ([]core.App, error) {
	return h.programs.installed(func(ask []string) map[string]string {
		id, ok := frontSession()
		out := map[string]string{}
		if ok {
			_ = h.ask(core.Seat{Session: id}, "names", ask, &out)
		}
		return out
	})
}

func (h *host) Icon(id string) []byte                { return h.programs.icon(id) }
func (h *host) Uninstall(app string) (string, error) { return h.programs.uninstall(app) }

type running struct {
	app    core.App
	user   string
	parent uint32
	born   int64
	since  time.Time // when it was asked to end
}

// watch closes programs that must not run, and suspends those whose time is up. New ones end at once; one that was open already is
// asked first, and has ten seconds to save.
func (h *host) watch(stop <-chan struct{}) {
	seen := map[uint32]*running{}
	told := map[string]time.Time{}
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		h.mu.Lock()
		p := h.plan
		h.mu.Unlock()
		h.sweep(p, seen, told)
	}
}

func (h *host) sweep(p *core.Plan, seen map[uint32]*running, told map[string]time.Time) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	here := map[uint32]bool{}
	names := map[uint32]string{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var fresh []uint32
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		here[e.ProcessID], names[e.ProcessID] = true, strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))
		if r := seen[e.ProcessID]; r == nil || base(r.app.Path) != names[e.ProcessID] && len(r.app.Keys) > 0 { // numbers are used again
			seen[e.ProcessID] = &running{parent: e.ParentProcessID}
			fresh = append(fresh, e.ProcessID)
		}
	}
	for pid := range seen {
		if !here[pid] {
			delete(seen, pid)
		}
	}
	for _, pid := range fresh {
		r := seen[pid]
		if x, user, err := h.programs.running(pid); err == nil {
			r.app, r.user = x, user
			r.born = born(pid)
		}
	}
	if p == nil || p.Seat.Account == "" {
		return
	}
	for pid, r := range seen {
		if r.user != p.Seat.Account || r.app.Essential {
			continue
		}
		tool := h.toolBlocked(p, r, names[r.parent])
		if !tool && (p.Installing && installer(r.app.Path) || !p.Block(r.app.App)) {
			r.since = time.Time{}
			continue
		}
		now := time.Now()
		young := now.Sub(time.Unix(0, r.born)) < 10*time.Second
		if r.since.IsZero() {
			r.since = now
			if n := r.app.ID(); now.Sub(told[n]) > 30*time.Second {
				told[n] = now
				h.log.Info("closing a program", "app", n, "account", p.Seat.Name)
				go h.blocked(r.app)
			}
			if !young {
				go func() { _ = h.ask(p.Seat, "close", pid, nil) }()
				continue
			}
		}
		if young || now.Sub(r.since) > 10*time.Second {
			kill(pid)
		}
	}
	h.suspend(p, seen)
}

// toolBlocked reports whether this is a command window or one like it, opened by the child. Many
// games start one in passing; those stay.
func (h *host) toolBlocked(p *core.Plan, r *running, parent string) bool {
	if p.Rules == nil || p.Installing || !tools[base(r.app.Path)] || !p.Rules.Flag("windows.block_tools", true) {
		return false
	}
	switch parent {
	case "", "explorer.exe", "svchost.exe", "sihost.exe", "runtimebroker.exe", "taskmgr.exe", "searchhost.exe", "startmenuexperiencehost.exe", "openwith.exe":
		return true
	}
	return tools[parent]
}

// installer reports whether a program lies where installers do.
func installer(path string) bool {
	return strings.Contains(path, "/downloads/") || strings.Contains(path, "/temp/") || base(path) == "msiexec.exe"
}

func born(pid uint32) int64 {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(p)
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(p, &c, &e, &k, &u) != nil {
		return 0
	}
	return c.Nanoseconds()
}

func kill(pid uint32) {
	if p, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
		_ = windows.TerminateProcess(p, 1)
		_ = windows.CloseHandle(p)
	}
}

func (h *host) Uptime() time.Duration { return windows.DurationSinceBoot() }

func exists(file string) bool { _, err := os.Stat(file); return err == nil }
