package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/miekg/dns"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/fake"
	"github.com/Cerothen/themis/agents/windows/rules"
)

type obj = fake.Obj

// page is a window of ours: it looks at the state and presses things.
type page struct {
	t         *testing.T
	base, key string
}

func open(t *testing.T, a *core.Agent) page {
	u := a.URL(1, "home")
	base, rest, _ := strings.Cut(u, "/#k=")
	key, _, _ := strings.Cut(rest, "&")
	return page{t, base, key}
}

func (p page) view() obj {
	p.t.Helper()
	r, err := http.Get(p.base + "/api/state?k=" + p.key)
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	var v struct{ View obj }
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		p.t.Fatal(err)
	}
	return v.View
}

func (p page) do(name string, in obj) obj {
	p.t.Helper()
	b, _ := json.Marshal(in)
	req, _ := http.NewRequest("POST", p.base+"/api/"+name, strings.NewReader(string(b)))
	req.Header.Set("X-Key", p.key)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ = io.ReadAll(r.Body)
	var out obj
	if err := json.Unmarshal(b, &out); err != nil {
		p.t.Fatalf("%s: %s %s", name, r.Status, b)
	}
	return out
}

// TestLive runs the agent on a computer that is only pretended, against the real server.
// Set THEMIS_SERVER to the server program.
func TestLive(t *testing.T) {
	bin := os.Getenv("THEMIS_SERVER")
	if bin == "" {
		t.Skip("THEMIS_SERVER isn't set")
	}
	core.DNSAddr, core.DNSAddr6, core.Version = "127.0.0.1:15353", "", "w26.12.220900"
	s, err := fake.StartServer(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	defer func() {
		if t.Failed() {
			t.Log(s.Log())
		}
	}()
	pc, kid, other := fake.New(), s.Kids[0], s.Kids[1]
	ctx, cancel := context.WithCancel(t.Context())
	out := io.Discard
	if testing.Verbose() {
		out = os.Stderr
	}
	a := core.New(t.TempDir(), pc, core.NewLog(out))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(what string, f func() bool) {
		t.Helper()
		for end := time.Now().Add(15 * time.Second); !f(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not seen: %s (page: %v; done: %v)", what, open(t, a).view(), pc.Events)
			}
		}
	}
	must(a.Pages(ctx))
	stopped := make(chan struct{})
	go func() { a.Run(ctx); close(stopped) }()
	defer func() { cancel(); <-stopped }()
	p := open(t, a)

	// Setting up.
	if v := p.view(); v["enrolled"] != false {
		t.Fatalf("before setup: %v", v)
	}
	set, err := s.Ticket()
	must(err)
	if r := p.do("setup", obj{"setup": obj{"server": set.Server, "token": set.Token, "ca": strings.Repeat("0", 64)}}); r["error"] != nil {
		t.Fatal(r)
	}
	wait("another server is refused", func() bool { return p.view()["link"] == "untrusted" })
	set, err = s.Ticket() // the first one is used up
	must(err)
	must(a.Use(*set))
	wait("enrolled", a.Enrolled)
	if r := p.do("setup", obj{"setup": obj{"server": set.Server, "token": "x"}}); r["error"] == nil {
		t.Error("a computer that is set up can be set up again")
	}
	var devs any
	must(s.Call("GET", "/devices", nil, &devs))
	dev := ""
	for _, d := range fake.Items(devs) {
		if d["os"] == "windows" && d["name"] == "Family PC" {
			dev = d["id"].(string)
		}
	}
	if dev == "" {
		t.Fatalf("the server doesn't list the computer: %v", devs)
	}
	var asg struct{ Users []obj }
	wait("accounts reach the server", func() bool {
		must(s.Call("GET", "/devices/"+dev+"/assignment", nil, &asg))
		return len(asg.Users) == 2
	})

	// Who it is.
	assign := func(def string, users ...obj) {
		t.Helper()
		if users == nil {
			users = []obj{}
		}
		in := obj{"loginMode": "ask", "childIds": []string{kid, other}, "users": users}
		if def != "" {
			in["loginMode"], in["defaultChildId"] = "default_child", def
		}
		must(s.Edit("device", dev, "/devices/"+dev+"/assignment", in))
	}
	must(s.Policy(kid, obj{"time.outside_windows": "unlimited"}))
	name := func() string {
		c, _ := p.view()["child"].(obj)
		s, _ := c["id"].(string)
		return s
	}
	assign("", obj{"key": fake.Child, "childId": kid})
	wait("the account's child", func() bool { return name() == kid })
	pc.Change(func(s *coreSeat) { s.Account = fake.Parent })
	wait("a parent's account has no rules", func() bool { return p.view()["exempt"] == true })
	pc.Change(func(s *coreSeat) { s.Account = fake.Child })
	assign("", obj{"key": fake.Child})
	wait("nobody is known", func() bool { return p.view()["asks"] == true && name() == "" })
	pc.Change(func(s *coreSeat) { s.Locked = true })
	wait("locked", func() bool { return p.view()["away"] == true })
	pc.Change(func(s *coreSeat) { s.Locked = false })
	wait("it asks who is there", func() bool { return pc.Did("open who") })
	must(s.Edit("child", other, "/children/"+other+"/credential", obj{"kind": "pin", "secret": "4711"}))
	wait("the PIN arrives", func() bool { r := p.do("signin", obj{"child": other, "secret": "0"}); return r["wrong"] == true })
	if r := p.do("signin", obj{"child": other, "secret": "4711"}); r["wrong"] != nil || name() != other {
		t.Fatalf("sign in: %v, %q", r, name())
	}
	assign(kid, obj{"key": fake.Child})
	wait("a switched child stays", func() bool { return name() == other })
	pc.Change(func(s *coreSeat) { s.Locked = true })
	wait("locked", func() bool { return p.view()["away"] == true })
	pc.Change(func(s *coreSeat) { s.Locked = false })
	wait("back to the usual child", func() bool { return name() == kid })

	// A policy that wants everybody to sign in: also here, where it would be the usual child.
	must1, err := s.Create("/policies", obj{"name": "Sign in", "kind": "device", "os": "windows", "settings": obj{"device.no_child_access": "must_sign_in", "device.volume_headphones_max": 40, "wifi.keep_on": true, "hardware.bluetooth_power": "off"}, "items": []obj{}})
	must(err)
	must(s.Edit("device", dev, "/devices/"+dev+"/policies", obj{"policyIds": []string{must1}}))
	pc.Show("explorer.exe")
	wait("nobody gets past the sign-in", func() bool { a.Tick(); return name() == "" && pc.Plan().Cover == "no_child" })
	if r := pc.Plan().Radios; r != (rules.Radios{WifiOn: true, Bluetooth: "off"}) {
		t.Errorf("the policy's Wi-Fi and Bluetooth: %+v", r)
	}
	if v := pc.Plan().Volume; v == nil || v.Headphones != 40 || v.Speaker != 100 {
		t.Errorf("the policy's limit for headphones: %+v", v)
	}
	if r := p.do("signin", obj{"child": other, "secret": "4712"}); r["wrong"] != true || name() != "" {
		t.Fatalf("a wrong PIN: %v", r)
	}
	if r := p.do("signin", obj{"child": other, "secret": "4711"}); r["wrong"] != nil || name() != other {
		t.Fatalf("sign in: %v, %q", r, name())
	}
	// The hours of the sample family may still cover it.
	wait("open after signing in", func() bool { a.Tick(); return pc.Plan().Cover != "no_child" })
	must(s.Edit("device", dev, "/devices/"+dev+"/policies", obj{"policyIds": []string{}}))
	pc.Change(func(s *coreSeat) { s.Locked = true })
	wait("locked again", func() bool { return p.view()["away"] == true })
	pc.Change(func(s *coreSeat) { s.Locked = false })
	wait("the usual child again", func() bool { return name() == kid })

	// Time.
	pc.Show("minecraft.exe")
	end, err := s.Window(kid, "time_limited", 1, nil)
	must(err)
	wait("a minute left", func() bool {
		d, _ := p.view()["day"].(obj)
		r, ok := d["remaining"].(float64)
		return ok && r <= 60
	})
	wait("the bar with the last minutes", func() bool { l := pc.Plan().Last; return l != nil && l.Runs && l.Seconds > 0 && l.Seconds <= 60 })
	// The desktop doesn't use time, so the bar stands still there.
	pc.Change(func(s *coreSeat) {
		s.Front = &core.App{App: rules.App{Keys: []string{rules.Shell}, System: true, Essential: true}}
	})
	wait("the bar stands still", func() bool { l := pc.Plan().Last; return l != nil && !l.Runs })
	still := pc.Plan().Last.Seconds
	for range 12 {
		pc.Pass(time.Second)
		a.Tick()
		if l := pc.Plan().Last; l == nil || l.Runs || l.Seconds != still {
			t.Fatalf("the bar on the desktop: %+v, was at %d", l, still)
		}
	}
	pc.Show("minecraft.exe")
	for range 35 {
		pc.Pass(2 * time.Second)
		a.Tick()
	}
	wait("time is up", func() bool { return pc.Plan().Cover == "time_up" })
	if pc.Plan().Last != nil {
		t.Error("the bar stays when time is up")
	}
	if pc.Plan().Block(fake.Program("minecraft.exe", "").App) {
		t.Error("running out of time ends programs")
	}
	// It is suspended after its time to save, and wakes with more time. Nothing else is.
	mine, word := fake.Program("minecraft.exe", "").App, fake.Program("winword.exe", "").App
	if pl := pc.Plan(); pl.Suspend || pl.Shut == nil || !pl.Shut(mine) || pl.Shut(rules.App{Keys: []string{core.Self}}) {
		t.Errorf("when time is up: suspend %v", pl.Suspend)
	}
	pc.Pass(61 * time.Second)
	wait("the game is suspended", func() bool { pl := pc.Plan(); return pl.Suspend && pl.Shut(mine) && pl.Shut(word) })
	if _, err := s.Command(dev, "sync", nil); err != nil {
		t.Fatal(err)
	}
	wait("parents see the time used", func() bool {
		var u obj
		must(s.Call("GET", "/reports/usage?childId="+kid, nil, &u))
		b, _ := json.Marshal(u)
		return strings.Contains(string(b), "minecraft.exe") || strings.Contains(string(b), "Minecraft")
	})
	var sample struct {
		Time []struct{ ID, ChildID string }
	}
	must(s.Call("GET", "/requests", nil, &sample))
	for _, x := range sample.Time {
		if x.ChildID == kid { // one at a time
			must(s.Call("POST", "/requests/time/"+x.ID, obj{"approve": false}, nil))
		}
	}
	if r := p.do("ask", obj{"minutes": 10, "reason": "Please"}); r["error"] != nil {
		t.Fatal(r)
	}
	request := ""
	wait("the request arrives", func() bool {
		var r struct{ Time []struct{ ID, Reason string } }
		must(s.Call("GET", "/requests", nil, &r))
		for _, x := range r.Time {
			if x.Reason == "Please" {
				request = x.ID
			}
		}
		return request != ""
	})
	must(s.Call("POST", "/requests/time/"+request, obj{"approve": true, "minutes": 10}, nil))
	wait("ten more minutes", func() bool { return pc.Plan().Cover == "" })
	if pl := pc.Plan(); pl.Suspend || pl.Shut != nil && pl.Shut(mine) {
		t.Error("the game stays suspended with time left")
	}
	must(end())

	// Clicking through a game: the time for it goes, and earning ends for the window.
	var all any
	must(s.Call("GET", "/games", nil, &all))
	sums := ""
	for _, g := range fake.Items(all) {
		if g["key"] == "arithmetic" {
			sums = g["id"].(string)
		}
	}
	earning, err := s.Create("/earnings", obj{"name": "Sums", "secondsPerCorrect": 60, "maxMinutesPerWindow": 30, "skips": 1, "skipWindowMinutes": 60, "repeatPenaltyPct": 10, "repeatForgetAfter": 15, "minSeconds": 0, "bankable": true,
		"arcadeToLearning": false, "items": []obj{{"gameId": sums, "timeMultiplierPct": 200}}})
	must(err)
	var me obj
	must(s.Call("GET", "/children/"+kid, nil, &me))
	for _, k := range []string{"$schema", "id", "createdAt", "updatedAt", "createdBy", "updatedBy", "usedBy"} {
		delete(me, k)
	}
	me["earningOverrideId"] = earning
	must(s.Edit("child", kid, "/children/"+kid, me))
	pc.Show(core.Self)
	end, err = s.Window(kid, "time_limited", 30, obj{"earningAllowed": true})
	must(err)
	bank := func() float64 {
		var b struct{ BankSeconds float64 }
		must(s.Call("GET", "/children/"+kid+"/time", nil, &b))
		return b.BankSeconds
	}
	before := bank()
	playing := func() obj { v, _ := p.view()["play"].(obj); return v }
	wait("a game to earn with", func() bool {
		id, _ := playing()["id"].(string)
		if id == "" {
			p.do("play", obj{})
		}
		return id != ""
	})
	for i := range 10 {
		v := playing()
		p.do("game", obj{"id": v["id"], "game": obj{"type": "ready"}})
		p.do("game", obj{"id": v["id"], "game": obj{"type": "submit", "passed": i < 3, "result": "{}"}})
		if i == 8 {
			_, err := s.Command(dev, "sync", nil)
			must(err) // some rounds are on the server already
			wait("the 360 s earned are in the bank", func() bool { return bank() == before+360 })
		}
		f, _ := playing()["feedback"].(obj)
		if stopped := f["text"] == "earn_revoked"; stopped != (i == 9) {
			t.Fatalf("answer %d: %v", i+1, f)
		}
		p.do("next", obj{"id": v["id"]})
	}
	if v := playing(); v["closed"] != "earn_revoked" {
		t.Errorf("earning goes on: %v", v)
	}
	p.do("quit", nil)
	wait("the rounds are marked and the time is gone", func() bool {
		var r struct {
			Days, Types []obj
			Rounds      []struct{ Revoked bool }
		}
		must(s.Call("GET", "/reports/learning?childId="+kid, nil, &r))
		n := 0
		for _, x := range r.Rounds {
			if x.Revoked {
				n++
			}
		}
		return n == 10 && bank() == before
	})
	must(end())

	// Apps, the web filter and commands.
	group, err := s.Create("/software-groups", obj{"name": "PC games", "os": "windows", "packages": []obj{{"packageName": "minecraft.exe"}}})
	must(err)
	sites, err := s.Create("/domain-groups", obj{"name": "Bad", "sourceUrl": "", "sourceFormat": "plain", "refreshHours": 24, "domains": []obj{{"domain": "blocked.example"}}})
	must(err)
	must(s.Policy(kid, obj{"time.outside_windows": "unlimited", "web.network_mode": "dns_filter"}, obj{"kind": "software", "softwareGroupId": group, "action": "deny", "limitMinutes": 0}, obj{"kind": "domain", "domainGroupId": sites, "action": "deny", "limitMinutes": 0}))
	game := fake.Program("minecraft.exe", "Minecraft")
	wait("a denied program is closed", func() bool {
		f := pc.Plan().Block
		return f != nil && f(game.App) && !f(fake.Program("winword.exe", "").App)
	})
	a.Blocked(game)
	if b, _ := p.view()["blocked"].(obj); b == nil || b["label"] != "Minecraft" || !pc.Did("open blocked") {
		t.Errorf("blocked page: %v", b)
	}
	wait("a blocked site gets no address", func() bool {
		q := new(dns.Msg)
		q.SetQuestion("www.blocked.example.", dns.TypeA)
		r, err := dns.Exchange(q, core.DNSAddr)
		return err == nil && (r.Rcode == dns.RcodeNameError || len(r.Answer) == 1 && strings.Contains(r.Answer[0].String(), "0.0.0.0"))
	})
	for _, c := range []struct {
		kind string
		in   obj
		did  string
	}{{"lock", nil, "lock"}, {"message", obj{"title": "Dinner", "body": "Now", "fullScreen": true}, "open message"}, {"screenshot", nil, ""}, {"create_user", obj{"name": "Guest"}, ""},
		{"set_lock_password", obj{"password": "abc123"}, "password abc123"}, {"uninstall_app", obj{"package": "chrome.exe"}, "uninstall chrome.exe"}, {"ring", nil, "ring"}, {"set_volume", obj{"percent": 30}, "volume 30"}} {
		r, err := s.Command(dev, c.kind, c.in)
		must(err)
		if r["status"] != "done" || c.did != "" && !pc.Did(c.did) {
			t.Errorf("%s: %v; done: %v", c.kind, r, pc.Events)
		}
	}
	// A live view gives pictures, and sound once that is asked for.
	r, err := s.Command(dev, "start_live_share", obj{"control": false})
	must(err)
	if r["status"] != "done" || slices.ContainsFunc(pc.Events, func(e string) bool { return strings.Contains(e, "hears") }) {
		t.Errorf("live view: %v, %v", r, pc.Events)
	}
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	view, err := s.Watch(ctx, dev, false)
	must(err)
	must(view.Write(ctx, websocket.MessageText, []byte(`{"type":"sound","on":true}`)))
	next := func(sound bool) {
		t.Helper()
		for {
			kind, b, err := view.Read(ctx)
			must(err)
			if kind != websocket.MessageBinary {
				continue // who watches
			}
			if bytes.HasPrefix(b, []byte("SND1")) {
				if !sound || len(b) != 8+core.SoundRate/5 {
					t.Errorf("sound of %d bytes, asked for: %v", len(b), sound)
				}
				return
			}
			must(view.Write(ctx, websocket.MessageText, []byte(`{"type":"next"}`)))
			if !sound {
				return
			}
		}
	}
	next(false)
	// One that can put pictures together gets a whole one and then only what changes. A connection as
	// quick as this one gets a better size first, which begins with a whole one again.
	some, err := s.Watch(ctx, dev, true)
	must(err)
	sizes := []int{}
	for len(sizes) < 12 {
		kind, b, err := some.Read(ctx)
		must(err)
		if kind != websocket.MessageBinary {
			continue
		}
		if changes := bytes.HasPrefix(b, []byte("TIL1")); len(sizes) > 7 && !changes {
			t.Errorf("picture %d is a whole one of %d bytes", len(sizes), len(b))
		}
		sizes = append(sizes, len(b))
		must(some.Write(ctx, websocket.MessageText, []byte(`{"type":"next"}`)))
	}
	t.Logf("bytes of the first pictures: %v", sizes)
	_ = some.CloseNow()
	_, err = s.Command(dev, "start_live_share", obj{"control": false, "sound": true})
	must(err)
	next(true)
	if !slices.ContainsFunc(pc.Events, func(e string) bool { return strings.HasSuffix(e, "|A parent hears what this device plays.") }) {
		t.Errorf("nobody told the child about the sound: %v", pc.Events)
	}
	// The rules can be paused for as long as a parent is in control, and come back with the end of it.
	paused := func() bool {
		var d struct{ Now struct{ State string } }
		must(s.Call("GET", "/devices/"+dev+"/status", nil, &d))
		return d.Now.State == "paused"
	}
	share := func(in obj) { _, err := s.Command(dev, "start_live_share", in); must(err) }
	if pc.Awake() {
		t.Error("watching alone keeps the display on")
	}
	share(obj{"control": true, "pause": true})
	wait("the rules are paused", paused)
	wait("control keeps the display on", pc.Awake)
	share(obj{"control": true})
	time.Sleep(time.Second)
	if !paused() {
		t.Error("another start ended the pause")
	}
	share(obj{"control": false})
	wait("the rules are back without control", func() bool { return !paused() })
	wait("the display is left alone without control", func() bool { return !pc.Awake() })
	share(obj{"control": true, "pause": true})
	wait("the rules are paused again", paused)
	_ = view.CloseNow()
	_, err = s.Command(dev, "stop_live_share", nil)
	must(err)
	wait("the rules are back after the live view", func() bool { return !paused() })
	for _, kind := range []string{"suspend_app", "uninstall_app"} {
		r, _ := s.Command(dev, kind, obj{"package": core.Self}) // the server refuses it already
		if r["status"] == "done" || pc.Did("uninstall "+core.Self) {
			t.Errorf("%s of the agent itself: %v", kind, r)
		}
	}
	file, err := s.Upload("setup.exe", "/S", []byte("a program"))
	must(err)
	for _, c := range []struct {
		kind string
		in   obj
		did  string
	}{{"install_app", obj{"source": "file", "id": file}, "install file setup.exe /S a program"}, {"install_app", obj{"source": "winget", "id": "Mozilla.Firefox"}, "install winget Mozilla.Firefox"},
		{"install_manager", obj{"manager": "chocolatey"}, "add chocolatey"}, {"package_update", obj{"manager": "winget", "id": "Git.Git"}, "update winget Git.Git"},
		{"package_uninstall", obj{"manager": "winget", "id": "Git.Git"}, "remove winget Git.Git"}} {
		r, err := s.Command(dev, c.kind, c.in)
		must(err)
		if r["status"] != "done" || !pc.Did(c.did) {
			t.Errorf("%s: %v; done: %v", c.kind, r, pc.Events)
		}
	}
	r, err = s.Command(dev, "package_list", nil)
	must(err)
	if l, _ := json.Marshal(r["result"]); !strings.Contains(string(l), `"available":"2.47"`) || !strings.Contains(string(l), `"managers":[`) {
		t.Errorf("packages: %v", r)
	}
	r, err = s.Command(dev, "package_search", obj{"manager": "winget", "query": "paint"})
	must(err)
	if l, _ := json.Marshal(r["result"]); !strings.Contains(string(l), "Found.paint") {
		t.Errorf("package search: %v", r)
	}
	if err := s.Call("POST", "/devices/"+dev+"/commands", obj{"kind": "install_app", "payload": obj{"source": "winget", "id": "--evil"}}, nil); err == nil {
		t.Error("an id that is an option was taken")
	}

	// A terminal: what is typed arrives, a new size too, and it ends from either side.
	term := func() (string, func(want string)) {
		var o struct{ ID string }
		must(s.Call("POST", "/devices/"+dev+"/terminal", obj{"cols": 80, "rows": 24}, &o))
		var all string
		var at int64
		return o.ID, func(want string) {
			t.Helper()
			wait("the terminal shows "+want, func() bool {
				var v struct {
					Data  []byte
					Next  int64
					Ended bool
				}
				must(s.Call("GET", fmt.Sprintf("/terminals/%s/output?after=%d", o.ID, at), nil, &v))
				all, at = all+string(v.Data), v.Next
				return v.Ended && want == "" || want != "" && strings.Contains(all, want)
			})
		}
	}
	id, shows := term()
	shows("themis@")
	must(s.Call("POST", "/terminals/"+id+"/input", obj{"data": []byte("dir")}, nil))
	shows("said dir")
	must(s.Call("POST", "/terminals/"+id+"/input", obj{"size": obj{"cols": 100, "rows": 30}}, nil))
	shows("100x30")
	must(s.Call("POST", "/terminals/"+id+"/input", obj{"data": []byte("exit")}, nil))
	shows("")
	id, shows = term()
	must(s.Call("POST", "/terminals/"+id+"/input", obj{"data": []byte("ver")}, nil))
	shows("said ver")
	must(s.Call("DELETE", "/terminals/"+id, nil, nil))
	wait("the installed programs arrive", func() bool {
		var apps any
		must(s.Call("GET", "/devices/"+dev+"/apps", nil, &apps))
		return len(fake.Items(apps)) >= 2
	})

	// Letting go.
	if _, err := s.Create("/devices/"+dev+"/commands", obj{"kind": "offboard", "payload": obj{}}); err != nil {
		t.Fatal(err)
	}
	wait("it lets go", func() bool { return pc.Did("lift") && pc.Did("remove") })
	wait("the server forgets it", func() bool { return s.Call("GET", "/devices/"+dev, nil, nil) != nil })
}

type coreSeat = core.Seat
