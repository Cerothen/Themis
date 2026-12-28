package win

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Cerothen/themis/agents/windows/core"
)

// web is what the agent changes in Windows' own settings: the DNS servers of the network adapters,
// the firewall, policies in a child's account and the tunnel. Every change is written down before
// it is made, so that it can be undone by the next start or by the uninstaller.
type web struct {
	file string
	dir  string
	log  *slog.Logger

	mu     sync.Mutex
	plan   *core.Plan
	cut    []string // programs that lose the network, as account|file
	filter error    // why the filter can't be used now
	dns    []string
	poke   chan struct{}

	doing sync.Mutex // one change at a time; also guards s
	s     changes
}

// changes are what has to be undone.
type changes struct {
	DNS      map[string]adapterDNS  `json:"dns"`      // by the adapter's GUID
	Policies map[string][]policy    `json:"policies"` // by account
	Firewall []string               `json:"firewall"` // accounts
	Cut      []string               `json:"cut"`      // programs without network, as account|file
	Tunnel   string                 `json:"tunnel"`   // its configuration
	Screen   map[string]screenTimes `json:"screen"`   // by power plan
	Last     []string               `json:"last"`     // DNS servers that were in use
}

type adapterDNS struct{ V4, V6 string }

// policy is one value in an account's registry, and what was there before.
type policy struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Num  *int   `json:"num,omitempty"`
	Text string `json:"text,omitempty"`
	Had  bool   `json:"had"`
	WasN *int   `json:"wasNum,omitempty"`
	WasT string `json:"wasText,omitempty"`
}

func newWeb(dir string, log *slog.Logger) *web {
	w := &web{file: filepath.Join(dir, "changes.json"), dir: dir, log: log, poke: make(chan struct{}, 1), filter: errors.New("starting")}
	if b, err := os.ReadFile(w.file); err == nil {
		if err := json.Unmarshal(b, &w.s); err != nil {
			log.Error("the list of changes to undo is damaged", "err", err)
		}
	}
	if w.s.DNS == nil {
		w.s.DNS = map[string]adapterDNS{}
	}
	if w.s.Policies == nil {
		w.s.Policies = map[string][]policy{}
	}
	return w
}

func (w *web) save() error {
	b, err := json.Marshal(w.s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(w.file+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(w.file+".new", w.file)
}

// want takes a new plan; run does the rest, as some of it takes seconds.
func (w *web) want(p core.Plan) {
	w.mu.Lock()
	was := w.plan
	w.plan = &p
	w.mu.Unlock()
	if was == nil || was.Rules != p.Rules || was.Seat.Account != p.Seat.Account || was.Filter != p.Filter || was.WireGuard != p.WireGuard {
		w.hurry()
	}
}

func (w *web) hurry() {
	select {
	case w.poke <- struct{}{}:
	default:
	}
}

// run keeps Windows' settings as they should be. Networks come and go, so it looks again often.
func (w *web) run(stop <-chan struct{}, filterErr func() error) {
	for {
		w.mu.Lock()
		p := w.plan
		w.filter = filterErr()
		w.mu.Unlock()
		if p != nil {
			w.doing.Lock()
			w.settle(p)
			w.doing.Unlock()
		}
		select {
		case <-stop:
			return
		case <-w.poke:
		case <-time.After(5 * time.Second):
		}
	}
}

func (w *web) settle(p *core.Plan) {
	warn := func(what string, err error) {
		if err != nil {
			w.log.Warn("could not change "+what, "err", err)
		}
	}
	w.mu.Lock()
	ready := w.filter == nil
	gone := w.plan == nil
	w.mu.Unlock()
	if gone {
		return
	}
	w.mu.Lock()
	cut := w.cut
	w.mu.Unlock()
	warn("the firewall", w.block(cut))
	// At the sign-in screen things stay as they are; the next account may be the same one.
	if p.Filter && ready {
		warn("the DNS servers", w.point())
	} else if len(w.s.DNS) > 0 && (p.Seat.Active() || !ready) {
		warn("the DNS servers", w.unpoint())
	}
	w.remember()
	if sid := p.Seat.Account; sid != "" {
		warn("the account's settings", w.policies(sid, wanted(p)))
		warn("the firewall", w.firewall(sid, p.Filter && ready && p.Rules != nil && p.Rules.Flag("web.lockdown", false)))
	}
	if p.Seat.Active() {
		warn("the tunnel", w.tunnel(p.WireGuard))
		seconds := 0
		if p.Rules != nil {
			seconds = max(p.Rules.Int("device.screen_timeout_seconds", 0), 0)
		}
		warn("the screen timeout", w.screen(uint32(seconds)))
	}
}

// lift undoes everything.
func (w *web) lift() error {
	w.mu.Lock()
	w.plan, w.cut = nil, nil
	w.mu.Unlock()
	w.doing.Lock()
	defer w.doing.Unlock()
	errs := []error{w.unpoint(), w.tunnel(""), w.screen(0), w.block(nil)}
	for _, sid := range slices.Clone(w.s.Firewall) {
		errs = append(errs, w.firewall(sid, false))
	}
	for sid := range w.s.Policies {
		errs = append(errs, w.policies(sid, nil))
	}
	return errors.Join(errs...)
}

// release gives the DNS servers and the network back while the service doesn't run.
func (w *web) release() {
	w.doing.Lock()
	defer w.doing.Unlock()
	if err := w.unpoint(); err != nil {
		w.log.Error("could not give the DNS servers back", "err", err)
	}
	if err := w.block(nil); err != nil {
		w.log.Error("could not give programs the network back", "err", err)
	}
}

// --- DNS --------------------------------------------------------------------------------------------------

const (
	tcp4 = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\`
	tcp6 = `SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\Interfaces\`
)

type adapter struct {
	guid           string
	index4, index6 uint32
	servers        []string
	gateways       []string
}

// adapters are the network adapters in use now.
func adapters() (out []adapter) {
	size := uint32(32 << 10)
	var b []byte
	for {
		b = make([]byte, size)
		const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])), &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || size > 4<<20 {
			return nil
		}
	}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		x := adapter{guid: windows.BytePtrToString(a.AdapterName), index4: a.IfIndex, index6: a.Ipv6IfIndex}
		for s := a.FirstDnsServerAddress; s != nil; s = s.Next {
			x.servers = append(x.servers, address(&s.Address))
		}
		for s := a.FirstGatewayAddress; s != nil; s = s.Next {
			x.gateways = append(x.gateways, address(&s.Address))
		}
		out = append(out, x)
	}
	return out
}

// address keeps the zone of a link-local address, which the gateway of IPv6 usually has.
func address(s *windows.SocketAddress) string {
	ip, ok := netip.AddrFromSlice(s.IP())
	if !ok {
		return ""
	}
	if ip = ip.Unmap(); ip.Is6() && ip.IsLinkLocalUnicast() && s.Sockaddr.Addr.Family == windows.AF_INET6 {
		if n := (*windows.RawSockaddrInet6)(unsafe.Pointer(s.Sockaddr)).Scope_id; n != 0 {
			ip = ip.WithZone(fmt.Sprint(n))
		}
	}
	return ip.String()
}

func setting(at, guid, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, at+guid, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return s
}

// point makes every adapter ask the filter.
func (w *web) point() error {
	var errs []error
	defer func() {
		if errs != nil {
			flush()
		}
	}()
	for _, a := range adapters() {
		v4, v6 := setting(tcp4, a.guid, "NameServer"), setting(tcp6, a.guid, "NameServer")
		four, six := a.index4 != 0 && !pointed(v4, "127.0.0.1"), a.index6 != 0 && !pointed(v6, "::1")
		if !four && !six {
			continue
		}
		if got := servers(strings.Join(a.servers, ",")); len(got) > 0 {
			w.s.Last = got
		}
		old := w.s.DNS[a.guid]
		if four {
			old.V4 = strings.Join(servers(v4), ",")
		}
		if six {
			old.V6 = strings.Join(servers(v6), ",")
		}
		w.s.DNS[a.guid] = old
		if err := w.save(); err != nil {
			return err
		}
		if four {
			errs = append(errs, setDNS("ipv4", a.index4, "127.0.0.1"))
		}
		if six {
			errs = append(errs, setDNS("ipv6", a.index6, "::1"))
		}
	}
	return errors.Join(errs...)
}

// setDNS sets an adapter's own DNS servers; an empty list leaves them to the network.
func setDNS(family string, index uint32, list string) error {
	name := fmt.Sprintf("name=%d", index)
	all := servers(list)
	if list == "127.0.0.1" || list == "::1" {
		all = []string{list}
	}
	if len(all) == 0 {
		_, err := run(20*time.Second, nil, system32("netsh.exe"), "interface", family, "set", "dnsservers", name, "source=dhcp")
		return err
	}
	for i, s := range all {
		var err error
		if i == 0 {
			_, err = run(20*time.Second, nil, system32("netsh.exe"), "interface", family, "set", "dnsservers", name, "source=static", "address="+s, "validate=no")
		} else {
			_, err = run(20*time.Second, nil, system32("netsh.exe"), "interface", family, "add", "dnsservers", name, "address="+s, "validate=no")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *web) unpoint() error {
	if len(w.s.DNS) == 0 {
		return nil
	}
	here := map[string]adapter{}
	for _, a := range adapters() {
		here[a.guid] = a
	}
	var errs []error
	for guid, old := range w.s.DNS {
		a, up := here[guid]
		for _, f := range []struct {
			at, own, was, family string
			index                uint32
		}{{tcp4, "127.0.0.1", old.V4, "ipv4", a.index4}, {tcp6, "::1", old.V6, "ipv6", a.index6}} {
			if !pointed(setting(f.at, guid, "NameServer"), f.own) {
				continue // changed by somebody since
			}
			if up && f.index != 0 {
				errs = append(errs, setDNS(f.family, f.index, f.was))
				continue
			}
			// An adapter that isn't connected now reads this when it is.
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, f.at+guid, registry.SET_VALUE)
			if err == nil {
				err = k.SetStringValue("NameServer", f.was)
				_ = k.Close()
			}
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	clear(w.s.DNS)
	flush()
	return w.save()
}

// flush makes Windows forget the answers it got from other servers.
func flush() { _, _ = run(20*time.Second, nil, system32("ipconfig.exe"), "/flushdns") }

// remember works out where the filter sends its questions.
func (w *web) remember() {
	var out []string
	add := func(list []string) {
		for _, s := range list {
			if s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	var gates []string
	list := adapters()
	// Those that lead to the internet first; the others may know names of a VPN.
	slices.SortStableFunc(list, func(a, b adapter) int { return min(len(b.gateways), 1) - min(len(a.gateways), 1) })
	for _, a := range list {
		old, changed := w.s.DNS[a.guid]
		if !changed {
			add(servers(strings.Join(a.servers, ",")))
			continue
		}
		four, six := servers(old.V4), servers(old.V6)
		if len(four) == 0 {
			four = servers(setting(tcp4, a.guid, "DhcpNameServer"))
		}
		add(append(four, six...))
		gates = append(gates, a.gateways...)
	}
	if len(out) == 0 { // a network that only announces them over IPv6, which Windows doesn't write down
		add(gates)
		add(w.s.Last)
	}
	w.mu.Lock()
	if len(out) > 0 {
		w.dns = out
	}
	w.mu.Unlock()
}

func (h *host) Upstreams() []string {
	h.web.mu.Lock()
	defer h.web.mu.Unlock()
	return h.web.dns
}

// --- Firewall --------------------------------------------------------------------------------------------------

// firewall stops an account's programs from asking other DNS servers. Windows' own lookups come
// from a service, so they aren't touched.
func (w *web) firewall(sid string, on bool) error {
	has := slices.Contains(w.s.Firewall, sid)
	if has == on {
		return nil
	}
	const remove = `Get-NetFirewallRule -Group "` + serviceName + `-$env:THEMIS_ARG" -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction Stop; `
	if !on {
		if _, err := powershell(time.Minute, remove, sid); err != nil {
			return err
		}
		w.s.Firewall = slices.DeleteFunc(w.s.Firewall, func(s string) bool { return s == sid })
		return w.save()
	}
	w.s.Firewall = append(w.s.Firewall, sid)
	if err := w.save(); err != nil {
		return err
	}
	_, err := powershell(time.Minute, remove+`foreach ($p in 'UDP','TCP') { New-NetFirewallRule -DisplayName "`+Product+` DNS $p" -Group "`+serviceName+`-$env:THEMIS_ARG" -Direction Outbound -Action Block -Protocol $p -RemotePort 53,853 -LocalUser "D:(A;;CC;;;$env:THEMIS_ARG)" -ErrorAction Stop | Out-Null }`, sid)
	if err != nil {
		w.s.Firewall = slices.DeleteFunc(w.s.Firewall, func(s string) bool { return s == sid })
	}
	return err
}

// --- Policies in an account --------------------------------------------------------------------------------------

func num(key, name string, n int) policy { return policy{Key: key, Name: name, Num: &n} }

// wanted are the registry policies a plan asks for.
func wanted(p *core.Plan) (out []policy) {
	if p.Rules == nil {
		return nil
	}
	const system = `Software\Microsoft\Windows\CurrentVersion\Policies\System`
	if p.Rules.Flag("windows.block_task_manager", true) {
		out = append(out, num(system, "DisableTaskMgr", 1))
	}
	if p.Rules.Flag("windows.block_tools", true) {
		// 2 still lets programs run command files.
		out = append(out, num(system, "DisableRegistryTools", 1), num(`Software\Policies\Microsoft\Windows\System`, "DisableCMD", 2))
	}
	private := p.Rules.Flag("windows.block_private_browsing", true)
	for _, b := range []struct{ key, private string }{
		{`Software\Policies\Google\Chrome`, "IncognitoModeAvailability"},
		{`Software\Policies\Microsoft\Edge`, "InPrivateModeAvailability"},
		{`Software\Policies\BraveSoftware\Brave`, "IncognitoModeAvailability"},
		{`Software\Policies\Vivaldi`, "IncognitoModeAvailability"},
		{`Software\Policies\Chromium`, "IncognitoModeAvailability"},
	} {
		if private {
			out = append(out, num(b.key, b.private, 1), num(b.key, "BrowserGuestModeEnabled", 0))
			if strings.HasSuffix(b.key, "Brave") {
				out = append(out, num(b.key, "TorDisabled", 1))
			}
		}
		if p.Filter {
			out = append(out, policy{Key: b.key, Name: "DnsOverHttpsMode", Text: "off"})
		}
	}
	const firefox = `Software\Policies\Mozilla\Firefox`
	if private {
		out = append(out, num(firefox, "DisablePrivateBrowsing", 1))
	}
	if p.Filter {
		out = append(out, num(firefox+`\DNSOverHTTPS`, "Enabled", 0), num(firefox+`\DNSOverHTTPS`, "Locked", 1))
	}
	return out
}

func (a policy) same(b policy) bool {
	return a.Key == b.Key && a.Name == b.Name && a.Text == b.Text && (a.Num == nil) == (b.Num == nil) && (a.Num == nil || *a.Num == *b.Num)
}

// policies sets an account's policies to exactly this list, and undoes the others we set.
func (w *web) policies(sid string, list []policy) error {
	have := w.s.Policies[sid]
	if len(have) == len(list) {
		same := true
		for i := range list {
			same = same && have[i].same(list[i])
		}
		if same {
			return nil
		}
	}
	root, done, err := hive(sid)
	if err != nil {
		if len(list) == 0 && errors.Is(err, registry.ErrNotExist) { // the account is gone
			delete(w.s.Policies, sid)
			return w.save()
		}
		return err
	}
	defer done()
	var errs []error
	for _, old := range have {
		if !slices.ContainsFunc(list, func(n policy) bool { return n.Key == old.Key && n.Name == old.Name }) {
			errs = append(errs, old.undo(root))
		}
	}
	for i := range list {
		n := &list[i]
		if at := slices.IndexFunc(have, func(o policy) bool { return o.Key == n.Key && o.Name == n.Name }); at >= 0 {
			n.Had, n.WasN, n.WasT = have[at].Had, have[at].WasN, have[at].WasT
		} else {
			n.look(root)
		}
	}
	if w.s.Policies[sid] = list; len(list) == 0 {
		delete(w.s.Policies, sid)
	}
	if err := w.save(); err != nil {
		return err
	}
	for _, n := range list {
		errs = append(errs, n.set(root))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	const settingChange, abortIfHung = 0x1a, 2
	u32("SendMessageTimeoutW", 0xffff, settingChange, 0, uintptr(unsafe.Pointer(ptr("Policy"))), abortIfHung, 1000, 0)
	return nil
}

func (a *policy) look(root registry.Key) {
	k, err := registry.OpenKey(root, a.Key, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if n, _, err := k.GetIntegerValue(a.Name); err == nil {
		v := int(n)
		a.Had, a.WasN = true, &v
	} else if s, _, err := k.GetStringValue(a.Name); err == nil {
		a.Had, a.WasT = true, s
	}
}

func (a policy) set(root registry.Key) error {
	return put(root, a.Key, a.Name, a.Num, a.Text)
}

func put(root registry.Key, key, name string, n *int, text string) error {
	k, _, err := registry.CreateKey(root, key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if n != nil {
		return k.SetDWordValue(name, uint32(*n))
	}
	return k.SetStringValue(name, text)
}

func (a policy) undo(root registry.Key) error {
	if a.Had {
		return put(root, a.Key, a.Name, a.WasN, a.WasT)
	}
	k, err := registry.OpenKey(root, a.Key, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(a.Name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// hive opens an account's registry, which is loaded while it is signed in.
func hive(sid string) (registry.Key, func(), error) {
	open := func(name string) (registry.Key, error) {
		return registry.OpenKey(registry.USERS, name, registry.ALL_ACCESS)
	}
	if k, err := open(sid); err == nil {
		return k, func() { _ = k.Close() }, nil
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\`+sid, registry.QUERY_VALUE)
	if err != nil {
		return 0, nil, err
	}
	dir, _, err := k.GetStringValue("ProfileImagePath")
	_ = k.Close()
	if err != nil {
		return 0, nil, err
	}
	if dir, err = registry.ExpandString(dir); err != nil {
		return 0, nil, err
	}
	const name = serviceName + "-profile"
	if _, err := run(time.Minute, nil, system32("reg.exe"), "load", `HKU\`+name, filepath.Join(dir, "NTUSER.DAT")); err != nil {
		return 0, nil, err
	}
	unload := func() { _, _ = run(time.Minute, nil, system32("reg.exe"), "unload", `HKU\`+name) }
	at, err := open(name)
	if err != nil {
		unload()
		return 0, nil, err
	}
	return at, func() { _ = at.Close(); unload() }, nil
}

// --- WireGuard -----------------------------------------------------------------------------------------------------

func wireguardExe() string {
	return filepath.Join(os.Getenv("ProgramFiles"), `WireGuard\wireguard.exe`)
}

// tunnel runs this configuration as a service of WireGuard for Windows; "" ends it.
func (w *web) tunnel(conf string) error {
	if conf == w.s.Tunnel {
		return nil
	}
	exe, name := wireguardExe(), strings.ToLower(Product)
	if !exists(exe) {
		if conf == "" {
			w.s.Tunnel = ""
			return w.save()
		}
		return errors.New("WireGuard for Windows isn't installed")
	}
	if w.s.Tunnel != "" {
		if _, err := run(time.Minute, nil, exe, "/uninstalltunnelservice", name); err != nil {
			return err
		}
		time.Sleep(time.Second)
	}
	w.s.Tunnel = conf
	file := filepath.Join(w.dir, name+".conf")
	if err := w.save(); err != nil || conf == "" {
		_ = os.Remove(file)
		return err
	}
	if err := os.WriteFile(file, []byte(conf), 0o600); err != nil {
		return err
	}
	if _, err := run(time.Minute, nil, exe, "/installtunnelservice", file); err != nil {
		w.s.Tunnel = ""
		return err
	}
	return nil
}
