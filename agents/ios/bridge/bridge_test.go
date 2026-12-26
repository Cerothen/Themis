package bridge

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/fake"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// app stands in for the Swift side.
type app struct {
	store string
	sync.Mutex
	plan  core.Ahead
	plans int
	said  []string
	ended bool
	kinds string
}

func (a *app) Facts() string {
	return `{"name":"Test iPhone","model":"iPhone17,1","version":"iOS 26.2","build":26,"tier":"device_owner","zone":"America/Toronto","battery":80,"features":["blocking.app_block"],"missing":["integrity.prevent_uninstall"]}`
}
func (a *app) Uptime() int64 { return time.Now().UnixMilli() }
func (a *app) Open(string)   {}
func (a *app) Notify(title, body string) {
	a.Lock()
	a.said = append(a.said, title+"|"+body)
	a.Unlock()
}
func (a *app) Around(kinds string) string {
	a.Lock()
	defer a.Unlock()
	a.kinds = kinds
	return `{"charging":true,"connected":[{"name":"Car"}]}`
}
func (a *app) Search(names string) string {
	if names == "[]" {
		return ""
	}
	return `[{"name":"Beacon"}]`
}
func (a *app) Ring(bool)                   {}
func (a *app) Store(id, name, note string) { a.store = id }
func (a *app) Ended()                      { a.Lock(); a.ended = true; a.Unlock() }
func (a *app) Ahead(plan string) {
	a.Lock()
	defer a.Unlock()
	a.plan, a.plans = core.Ahead{}, a.plans+1
	if err := json.Unmarshal([]byte(plan), &a.plan); err != nil {
		panic(err)
	}
}
func (a *app) now() core.Ahead { a.Lock(); defer a.Unlock(); return a.plan }

// What the Swift side says about triggers, and what it can't.
func TestSurroundings(t *testing.T) {
	host := &app{}
	a, err := New(t.TempDir(), "i26.12.221530", host)
	if err != nil {
		t.Fatal(err)
	}
	p := &phone{a}
	if s := p.Around([]string{"charging"}); !s.Charging || s.Connected[0].Name != "Car" || s.Wifi != nil || host.kinds != `["charging"]` {
		t.Errorf("%+v %s", s, host.kinds)
	}
	if got := p.Search([]rules.Trigger{{Name: "Beacon"}}); len(got) != 1 || got[0].Name != "Beacon" {
		t.Errorf("%+v", got)
	}
	if got := p.Search([]rules.Trigger{{Address: "00:11:22:33:44:55"}}); got != nil {
		t.Errorf("found without a name: %+v", got)
	}
	if _, err := p.Everything(); err == nil {
		t.Error("Bluetooth is off")
	}
}

// TestLive runs the agent of the iPhone app against the real server: THEMIS_SERVER names it.
func TestLive(t *testing.T) {
	bin := os.Getenv("THEMIS_SERVER")
	if bin == "" {
		t.Skip("THEMIS_SERVER isn't set")
	}
	s, err := fake.StartServer(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	host, dir := &app{}, t.TempDir()
	a, err := New(dir, "i26.12.221530", host)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	wait := func(what string, f func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !f(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not seen: %s (%+v)\n%s", what, host.now(), s.Log())
			}
		}
	}
	a.Start()
	defer func() { a.Stop() }()
	a.Front(true, "en-CA")
	key := ""
	page := func() {
		address := a.URL("home")
		if !strings.HasPrefix(address, Scheme+"://pages/#k=") {
			t.Fatal(address)
		}
		key, _, _ = strings.Cut(strings.SplitN(address, "#k=", 2)[1], "&")
	}
	page()
	call := func(name string, in fake.Obj) fake.Obj {
		t.Helper()
		b, _ := json.Marshal(in)
		r, err := a.Serve("POST", Scheme+"://pages/api/"+name, `{"X-Key":"`+key+`","Content-Type":"text/plain"}`, b)
		must(err)
		var out fake.Obj
		if err := json.Unmarshal(r.Body, &out); err != nil || out["error"] != nil {
			t.Fatalf("%s: %d %s", name, r.Status, r.Body)
		}
		return out
	}
	view := func() fake.Obj {
		t.Helper()
		r, err := a.Serve("GET", Scheme+"://pages/api/state?since=&k="+key, "{}", nil)
		must(err)
		var out struct{ View fake.Obj }
		must(json.Unmarshal(r.Body, &out))
		return out.View
	}

	// The pages and what they need.
	r, err := a.Serve("GET", Scheme+"://pages/", "{}", nil)
	must(err)
	if r.Status != 200 || !strings.Contains(string(r.Body), "app.js") || !strings.Contains(r.Headers, "frame-src "+Scheme+":") {
		t.Fatalf("page: %d %s %s", r.Status, r.Headers, r.Body)
	}
	if r, _ := a.Serve("GET", Scheme+"://pages/api/state?since=", "{}", nil); r.Status != 403 {
		t.Fatalf("without a key: %d", r.Status)
	}
	if _, err := a.Serve("GET", "https://example.org/", "{}", nil); err == nil {
		t.Fatal("answered for another address")
	}

	// Setting up, and a child for it.
	set, err := s.TicketFor("ios")
	must(err)
	call("setup", fake.Obj{"setup": fake.Obj{"server": set.Server, "token": set.Token, "ca": set.CA}})
	wait("enrolled", a.Enrolled)
	var devs any
	must(s.Call("GET", "/devices", nil, &devs))
	dev := ""
	for _, d := range fake.Items(devs) {
		if d["name"] == "Test iPhone" && d["os"] == "ios" {
			dev = d["id"].(string)
		}
	}
	if dev == "" {
		t.Fatalf("no iOS device: %v", devs)
	}
	kid := s.Kids[0]
	group := func(name, id string) string {
		out, err := s.Create("/software-groups", fake.Obj{"name": name, "os": "ios", "packages": []fake.Obj{{"packageName": id}}})
		must(err)
		return out
	}
	never, always, some := group("Never", "com.example.Never"), group("Always", "com.example.Always"), group("Some", "com.example.Some")
	must(s.Policy(kid, fake.Obj{"time.outside_windows": "unlimited"},
		fake.Obj{"kind": "software", "softwareGroupId": never, "action": "deny", "limitMinutes": 0},
		fake.Obj{"kind": "software", "softwareGroupId": always, "action": "allow", "limitMinutes": 0},
		fake.Obj{"kind": "software", "softwareGroupId": some, "action": "limit", "limitMinutes": 20}))
	must(s.Edit("device", dev, "/devices/"+dev+"/assignment", fake.Obj{"loginMode": "ask", "childIds": s.Kids[:2], "users": []fake.Obj{}}))

	// Everything is blocked until a child signs in, who then stays signed in behind other apps.
	wait("sign-in first", func() bool {
		p := host.now()
		return len(p.Steps) > 0 && p.Steps[0].All && p.Steps[0].Reason == "no_child"
	})
	call("signin", fake.Obj{"child": kid})
	a.Front(false, "en-CA")
	wait("open for the child", func() bool { p := host.now(); return p.Child == kid && !p.Steps[0].All && len(p.Groups) == 3 })
	p := host.now()
	if len(p.Steps[0].Shut) != 1 || p.Steps[0].Shut[0] != never || !p.KeepApps {
		t.Fatalf("groups: %+v", p)
	}

	// A limited hour: the time is counted while the app sleeps, then everything but one group closes.
	a.Front(true, "en-CA")
	end, err := s.Window(kid, "time_limited", 10, nil)
	must(err)
	wait("the window", func() bool { p := host.now(); return p.Steps[0].Left != nil && *p.Steps[0].Left == 600 })
	p = host.now()
	if len(p.Steps) < 2 || p.Steps[1].Left != nil || p.Steps[1].At.Sub(p.Steps[0].At) > time.Hour {
		t.Fatalf("no step after the window: %+v", p.Steps)
	}
	used := func(group string, seconds int64) core.Used {
		return core.Used{Child: kid, Ref: p.Steps[0].Ref, Group: group, Seconds: seconds, Counted: true, At: time.Now()}
	}
	count := func(u ...core.Used) { b, _ := json.Marshal(u); must(a.Count(string(b))) }
	count(used("", 300), used(some, 120))
	wait("five minutes left", func() bool { p := host.now(); return p.Steps[0].Left != nil && *p.Steps[0].Left == 300 })
	for _, g := range host.now().Groups {
		if g.ID == some && (g.Left == nil || *g.Left != 18*60 || *g.Limit != 20*60) {
			t.Fatalf("the group's own limit: %+v", g)
		}
	}
	count(used("", 300))
	wait("time is up", func() bool {
		s := host.now().Steps[0]
		return s.All && s.Reason == "time_up" && len(s.Open) == 1 && s.Open[0] == always
	})
	if v := view(); v["os"] != "ios" || v["cover"] != "time_up" {
		t.Fatalf("page: %v %v", v["os"], v["cover"])
	}
	must(end())
	wait("no limit again", func() bool { return !host.now().Steps[0].All })

	// It knows who was signed in after a restart.
	a.Stop()
	a, err = New(dir, "i26.12.221530", host)
	must(err)
	a.Start()
	a.Front(true, "en-CA")
	page()
	wait("still signed in", func() bool { c, _ := view()["child"].(fake.Obj); return c["id"] == kid })

	// A free-time or earning game runs at an address of its own.
	if _, err := s.Command(dev, "message", fake.Obj{"title": "Dinner", "body": "Now"}); err != nil {
		t.Fatal(err)
	}
	host.Lock()
	if len(host.said) == 0 || host.said[len(host.said)-1] != "Dinner|Now" {
		t.Errorf("message: %v", host.said)
	}
	host.Unlock()

	// Letting go.
	if _, err := s.Command(dev, "sync", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("/devices/"+dev+"/commands", fake.Obj{"kind": "offboard", "payload": fake.Obj{}}); err != nil {
		t.Fatal(err)
	}
	a.Sync()
	wait("ended", func() bool { host.Lock(); defer host.Unlock(); return host.ended })
}
