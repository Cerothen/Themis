package win

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
)

var ntdll = windows.NewLazySystemDLL("ntdll.dll")

// suspender holds the programs that stand still.
type suspender struct {
	file string // those that nothing wakes by itself when this service ends
	log  *slog.Logger

	mu      sync.Mutex
	held    map[uint32]*still
	refused map[uint32]refusal
	leaving map[string]time.Time // accounts that sign out: nothing is suspended until then
	ended   bool

	seeing    bool // the helper is being asked
	shown     map[uint32]bool
	shownAt   time.Time
	shownUser string
}

// still is one suspended program.
type still struct {
	process windows.Handle
	change  windows.Handle // Windows 11: closing it wakes the program, also when this service crashes
	times   int            // otherwise: how often it was suspended, which is how often it has to be resumed
	born    int64
	user    string
	app     rules.App
	host    uint32        // the program a web view belongs to
	ran     time.Duration // processor time when it was last looked at
}

// refusal is a program that can't be suspended. It loses the network instead.
type refusal struct {
	user string
	app  rules.App
}

// kept is a program in the file.
type kept struct {
	PID   uint32 `json:"pid"`
	Born  int64  `json:"born"`
	Times int    `json:"times"`
}

func newSuspender(dir string, log *slog.Logger) *suspender {
	return &suspender{file: filepath.Join(dir, "suspended.json"), log: log, held: map[uint32]*still{}, refused: map[uint32]refusal{}, leaving: map[string]time.Time{}}
}

// failed is the error of a function of ntdll.
func failed(status uintptr) error {
	if int32(status) < 0 {
		return windows.NTStatus(uint32(status))
	}
	return nil
}

func suspendProcess(p windows.Handle) error {
	f := ntdll.NewProc("NtSuspendProcess")
	if err := f.Find(); err != nil {
		return err
	}
	return failed(call(f, uintptr(p)))
}

func resumeProcess(p windows.Handle) error {
	return failed(call(ntdll.NewProc("NtResumeProcess"), uintptr(p)))
}

// changeState suspends a process for as long as the handle it returns is open (Windows 11).
func changeState(p windows.Handle) (windows.Handle, error) {
	create, change := ntdll.NewProc("NtCreateProcessStateChange"), ntdll.NewProc("NtChangeProcessState")
	if create.Find() != nil || change.Find() != nil {
		return 0, errors.ErrUnsupported
	}
	var at windows.Handle
	o := windows.OBJECT_ATTRIBUTES{}
	o.Length = uint32(unsafe.Sizeof(o))
	const setAttributes, suspend = 1, 0
	if err := failed(call(create, uintptr(unsafe.Pointer(&at)), setAttributes, uintptr(unsafe.Pointer(&o)), uintptr(p), 0)); err != nil {
		return 0, err
	}
	if err := failed(call(change, uintptr(at), uintptr(p), suspend, 0, 0, 0)); err != nil {
		_ = windows.CloseHandle(at)
		return 0, err
	}
	return at, nil
}

// worked is the processor time a process used.
func worked(p windows.Handle) time.Duration {
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(p, &c, &e, &k, &u) != nil {
		return 0
	}
	n := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(n(k)+n(u)) * 100
}

// save writes down what has to be resumed by hand. The caller holds the lock.
func (s *suspender) save() error {
	list := []kept{}
	for pid, x := range s.held {
		if x.times > 0 {
			list = append(list, kept{pid, x.born, x.times})
		}
	}
	if len(list) == 0 {
		if err := os.Remove(s.file); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.file+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(s.file+".new", s.file)
}

// recover wakes what a service that ended without a word left suspended.
func (s *suspender) recover() {
	b, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var list []kept
	if err := json.Unmarshal(b, &list); err != nil {
		s.log.Error("the list of suspended programs is damaged", "err", err)
	}
	for _, x := range list {
		if x.Born == 0 || born(x.PID) != x.Born { // it ended, and the number is another's
			continue
		}
		p, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME, false, x.PID)
		if err != nil {
			s.log.Warn("could not wake a program", "pid", x.PID, "err", err)
			continue
		}
		for range min(x.Times, 100) {
			_ = resumeProcess(p)
		}
		_ = windows.CloseHandle(p)
	}
	_ = os.Remove(s.file)
}

// suspend stops one process. The caller holds the lock.
func (s *suspender) suspend(pid uint32, x still) error {
	const base = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.PROCESS_SUSPEND_RESUME
	p, err := windows.OpenProcess(base|windows.PROCESS_SET_INFORMATION, false, pid)
	if err == nil {
		if x.change, err = changeState(p); err != nil {
			_ = windows.CloseHandle(p)
		}
	}
	if err != nil {
		if p, err = windows.OpenProcess(base, false, pid); err != nil {
			return err
		}
	}
	x.process, x.ran = p, -1
	if x.change == 0 {
		x.times = 1
	}
	s.held[pid] = &x
	if x.times > 0 {
		// Written down first, so that the next start wakes it if this one breaks now.
		if err = s.save(); err == nil {
			err = suspendProcess(p)
		}
		if err != nil {
			delete(s.held, pid)
			_ = windows.CloseHandle(p)
			return errors.Join(err, s.save())
		}
	}
	return nil
}

// wake lets one process go on. The caller holds the lock and saves.
func (s *suspender) wake(pid uint32) {
	x := s.held[pid]
	if x == nil {
		return
	}
	delete(s.held, pid)
	if x.change != 0 {
		_ = windows.CloseHandle(x.change)
	}
	for range x.times {
		if err := resumeProcess(x.process); err != nil && !ended(x.process) {
			s.log.Warn("could not wake a program", "app", x.app.ID(), "err", err)
		}
	}
	_ = windows.CloseHandle(x.process)
}

// wakeAll wakes the programs of an account, or everybody's when user is empty.
func (s *suspender) wakeAll(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.held)
	for pid, x := range s.held {
		if user == "" || x.user == user {
			s.wake(pid)
		}
	}
	for pid, x := range s.refused {
		if user == "" || x.user == user {
			delete(s.refused, pid)
		}
	}
	if len(s.held) != n {
		s.log.Info("woke all suspended programs")
		s.saved()
	}
}

func (s *suspender) saved() {
	if err := s.save(); err != nil {
		s.log.Warn("could not write down what is suspended", "err", err)
	}
}

// close wakes everything for good.
func (s *suspender) close() {
	s.mu.Lock()
	s.ended = true
	s.mu.Unlock()
	s.wakeAll("")
}

// leave wakes an account's programs, so that they can save and end while Windows signs it out.
func (s *suspender) leave(user string) {
	if user == "" {
		return
	}
	s.mu.Lock()
	s.leaving[user] = time.Now().Add(time.Minute)
	s.mu.Unlock()
	s.wakeAll(user)
}

// allow wakes what the rules let run again. Other accounts' programs wait until somebody is there.
func (s *suspender) allow(p *core.Plan) {
	if p.Seat.Account == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	open := func(user string, x rules.App) bool {
		return user == p.Seat.Account && (p.Shut == nil || !p.Shut(x))
	}
	for pid, x := range s.refused {
		if open(x.user, x.app) {
			delete(s.refused, pid)
		}
	}
	woken := []string{}
	for _, views := range []bool{false, true} { // a web view goes with its program
		for pid, x := range s.held {
			if views != (x.host != 0) || views && s.held[x.host] != nil || !views && !open(x.user, x.app) {
				continue
			}
			s.wake(pid)
			if !views {
				woken = append(woken, x.app.ID())
			}
		}
	}
	if len(woken) > 0 {
		s.log.Info("programs go on", "apps", strings.Join(woken, ", "))
		s.saved()
	}
}

// check looks after what is suspended: some ended, and in some a new thread runs.
func (s *suspender) check(seen map[uint32]*running) {
	changed := false
	for pid := range s.refused {
		if seen[pid] == nil {
			delete(s.refused, pid)
		}
	}
	for pid, x := range s.held {
		if ended(x.process) {
			s.wake(pid)
			changed = true
			continue
		}
		was := x.ran
		x.ran = worked(x.process)
		if was < 0 || x.ran-was < 30*time.Millisecond {
			continue
		}
		if x.change != 0 || x.times >= 5 {
			if _, known := s.refused[pid]; !known {
				s.log.Warn("a program runs although it is suspended", "app", x.app.ID())
				s.refused[pid] = refusal{x.user, x.app}
			}
			continue
		}
		x.times++
		if s.save() != nil || suspendProcess(x.process) != nil {
			x.times--
		}
		changed = true
	}
	if changed {
		s.saved()
	}
}

// pids are all that stand still, in order.
func (s *suspender) pids() []uint32 { return slices.Sorted(maps.Keys(s.held)) }

// cut are the programs that lose the network, as the firewall needs them.
func (s *suspender) cut() []string {
	out := map[string]bool{}
	for _, x := range s.refused {
		if x.app.Path != "" {
			out[x.user+"|"+strings.ReplaceAll(x.app.Path, "/", `\`)] = true
		}
	}
	return slices.Sorted(maps.Keys(out))
}

// look asks the helper now and then which programs have a window. The caller holds the lock.
func (h *host) look(p *core.Plan) {
	s := h.still
	if s.seeing || s.shownUser == p.Seat.Account && time.Since(s.shownAt) < 2*time.Second {
		return
	}
	s.seeing = true
	go func() {
		var list []uint32
		err := h.ask(p.Seat, "windows", nil, &list)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.seeing, s.shownAt, s.shownUser = false, time.Now(), p.Seat.Account
		s.shown = map[uint32]bool{}
		if err != nil {
			return
		}
		for _, pid := range list {
			s.shown[pid] = true
		}
	}()
}

// tellStill tells the helper what is suspended, because calls into such a program never return. It
// has to know before; an error means that it doesn't.
func (at *attached) tellStill(w *wire, pids []uint32) error {
	at.mu.Lock()
	same := slices.Equal(at.still, pids)
	at.mu.Unlock()
	if same {
		return nil
	}
	if err := w.ask("still", pids, nil, 2*time.Second); err != nil {
		return err
	}
	at.mu.Lock()
	at.still = pids
	at.mu.Unlock()
	return nil
}

// suspend keeps the programs suspended that should be. It follows every sweep.
func (h *host) suspend(p *core.Plan, seen map[uint32]*running) {
	s := h.still
	s.allow(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() { h.web.cutOff(s.cut()) }()
	s.check(seen)
	at, w, err := h.reach(p.Seat.Session)
	if err != nil || p.Seat.Account == "" || at.account.sid != p.Seat.Account {
		return
	}
	if !p.Suspend || p.Shut == nil || s.ended || time.Now().Before(s.leaving[p.Seat.Account]) {
		_ = at.tellStill(w, s.pids())
		return
	}
	at.mu.Lock()
	covered := at.last.Covered && time.Since(at.at) < 5*time.Second
	at.mu.Unlock()
	if p.Cover != "" && !covered {
		return // the page has to come to the front first
	}
	h.look(p)
	if s.shownUser != p.Seat.Account || time.Since(s.shownAt) > 6*time.Second {
		return
	}
	all := make(map[uint32]proc, len(seen))
	for pid, r := range seen {
		x := proc{parent: r.parent, born: r.born}
		if r.user == p.Seat.Account && len(r.app.Keys) > 0 {
			x.view = r.app.Essential && base(r.app.Path) == "msedgewebview2.exe"
			// The desktop stands still for nothing, whatever else is known about its file.
			desk := essential[base(r.app.Path)] && isSystem(r.app.Path, h.programs.windir)
			x.may = !r.app.Essential && !r.app.System && !desk && p.Shut(r.app.App)
		}
		all[pid] = x
	}
	var fresh []uint32
	for pid := range toSuspend(all, s.shown) {
		if _, no := s.refused[pid]; !no && s.held[pid] == nil {
			fresh = append(fresh, pid)
		}
	}
	if len(fresh) == 0 {
		_ = at.tellStill(w, s.pids())
		return
	}
	slices.Sort(fresh)
	if err := at.tellStill(w, slices.Sorted(slices.Values(append(s.pids(), fresh...)))); err != nil {
		h.log.Warn("the helper isn't ready for suspended programs", "err", err)
		return
	}
	names := map[string]bool{}
	for _, pid := range fresh {
		r := seen[pid]
		x := still{born: r.born, user: r.user, app: r.app.App}
		if all[pid].view {
			if x.host = showsIn(all, pid); s.held[x.host] == nil && !slices.Contains(fresh, x.host) {
				continue
			}
		}
		switch err := s.suspend(pid, x); {
		case err == nil:
			names[r.app.ID()] = true
		case errors.Is(err, windows.ERROR_INVALID_PARAMETER): // it ended meanwhile
		default:
			h.log.Warn("a program can't be suspended; it loses the network", "app", r.app.ID(), "err", err)
			s.refused[pid] = refusal{r.user, r.app.App}
		}
	}
	if len(names) > 0 {
		h.log.Info("suspended programs whose time is up", "apps", strings.Join(slices.Sorted(maps.Keys(names)), ", "), "account", p.Seat.Name)
	}
}

// cutOff takes the network from programs that can't be suspended, each as account|file; run does it.
func (w *web) cutOff(list []string) {
	w.mu.Lock()
	same := slices.Equal(w.cut, list)
	w.cut = list
	w.mu.Unlock()
	if !same {
		w.hurry()
	}
}

// block puts firewall rules in place for exactly these programs. The caller holds doing.
func (w *web) block(list []string) error {
	if slices.Equal(w.s.Cut, list) {
		return nil
	}
	old := w.s.Cut
	w.s.Cut = slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(old), list...))))
	if err := w.save(); err != nil { // before the change, so that it can be undone
		w.s.Cut = old
		return err
	}
	const group = serviceName + "-suspended"
	script := `Get-NetFirewallRule -Group "` + group + `" -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction Stop; `
	if len(list) > 0 {
		script += `foreach ($l in $env:THEMIS_ARG -split "` + "`n" + `") { $sid, $file = $l -split '\|', 2; foreach ($d in 'Outbound','Inbound') { New-NetFirewallRule -DisplayName "` + Product + ` suspended $d" -Group "` + group + `" -Direction $d -Action Block -Program $file -LocalUser "D:(A;;CC;;;$sid)" -ErrorAction Stop | Out-Null } }`
	}
	if _, err := powershell(time.Minute, script, strings.Join(list, "\n")); err != nil {
		return fmt.Errorf("the programs that lose the network: %w", err)
	}
	w.s.Cut = list
	return w.save()
}
