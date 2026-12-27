package win

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"tinygo.org/x/bluetooth"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// Around implements core.Senser.
func (h *host) Around(kinds []string) (s rules.Surroundings) {
	wants := func(kind string) bool { return slices.Contains(kinds, kind) }
	onWifi := wants(rules.OnWifi) || wants(rules.WifiSeen)
	if onWifi || wants(rules.NoInternet) {
		inCOM(func() {
			if onWifi {
				var id windows.GUID
				if s.Wifi, id = wifiNow(); s.Wifi == nil && id != (windows.GUID{}) {
					s.Wifi = wifiByNetwork(id)
				}
			}
			s.Offline = wants(rules.NoInternet) && !online()
		})
	}
	s.Charging = wants(rules.Charging) && plugged()
	if wants(rules.BluetoothConnected) || wants(rules.BluetoothSeen) {
		for _, d := range knownDevices(0) {
			if d.Connected {
				s.Connected = append(s.Connected, d)
			}
		}
	}
	return s
}

// searchFor is how long a search takes at most.
const searchFor = 6 * time.Second

// Search implements core.Senser. Bluetooth LE devices announce themselves. A car or speaker does so
// only while it waits to be paired, but one whose address is known answers a call, paired or not.
func (h *host) Search(wanted []rules.Trigger) []rules.Nearby {
	if !hasBluetooth() {
		return nil
	}
	found := make(chan rules.Nearby, 64)
	fits := func(d rules.Nearby) bool {
		return slices.ContainsFunc(wanted, func(w rules.Trigger) bool { return w.Fits(d) })
	}
	called := map[string]bool{}
	call := func(d rules.Nearby) {
		if a, ok := parseMAC(d.Address); ok && !called[strings.ToUpper(d.Address)] {
			called[strings.ToUpper(d.Address)] = true
			go func() {
				if answers(a) {
					found <- d
				}
			}()
		}
	}
	for _, w := range wanted {
		call(rules.Nearby{Name: w.Name, Address: w.Address})
	}
	for _, d := range knownDevices(0) { // paired ones, for those who are known by name only
		if fits(d) {
			call(d)
		}
	}
	stop := h.advertised(func(d rules.Nearby) {
		if fits(d) {
			select {
			case found <- d:
			default:
			}
		}
	})
	defer stop()
	select {
	case d := <-found:
		return []rules.Nearby{d}
	case <-time.After(searchFor):
		return nil
	}
}

// Everything implements core.Senser.
func (h *host) Everything() ([]rules.Nearby, error) {
	if !hasBluetooth() {
		return nil, errors.New("this computer has no Bluetooth, or it is off")
	}
	var mu sync.Mutex
	all := map[string]rules.Nearby{}
	add := func(d rules.Nearby) {
		mu.Lock()
		defer mu.Unlock()
		if old, ok := all[d.Address]; ok {
			d.Paired, d.Connected = d.Paired || old.Paired, d.Connected || old.Connected
			if d.Name == "" {
				d.Name = old.Name
			}
		}
		all[d.Address] = d
	}
	stop := h.advertised(add)
	for _, d := range knownDevices(8) { // 8 times 1.28 seconds
		add(d)
	}
	stop()
	mu.Lock()
	defer mu.Unlock()
	return sortNearby(all), nil
}

// inCOM runs f on a thread that may use COM.
func inCOM(f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // and never unlocked: the thread ends with this
		call(ole32.NewProc("CoInitializeEx"), 0, 0)
		f()
	}()
	<-done
}

func plugged() bool {
	var s struct {
		ac, flag, percent, saver byte
		life, full               uint32
	}
	// Without a battery, always.
	return call(kernel32.NewProc("GetSystemPowerStatus"), uintptr(unsafe.Pointer(&s))) != 0 && s.ac == 1
}

// --- Bluetooth ------------------------------------------------------------------------------------------------

var bluetoothAPI = windows.NewLazySystemDLL("BluetoothApis.dll")

func hasBluetooth() bool {
	params := struct{ size uint32 }{4}
	var radio windows.Handle
	find := call(bluetoothAPI.NewProc("BluetoothFindFirstRadio"), uintptr(unsafe.Pointer(&params)), uintptr(unsafe.Pointer(&radio)))
	if find == 0 {
		return false
	}
	_ = windows.CloseHandle(radio)
	call(bluetoothAPI.NewProc("BluetoothFindRadioClose"), find)
	return true
}

type btSearch struct {
	size                                                   uint32
	authenticated, remembered, unknown, connected, inquiry int32
	timeout                                                uint8 // times 1.28 seconds
	radio                                                  windows.Handle
}

type btDevice struct {
	size                                 uint32
	address                              uint64
	class                                uint32
	connected, remembered, authenticated int32
	seen, used                           windows.Systemtime
	name                                 [248]uint16
}

// knownDevices are the classic devices that Windows knows, and with an inquiry of so many times 1.28
// seconds also those that let themselves be found.
func knownDevices(inquiry uint8) (out []rules.Nearby) {
	s := btSearch{authenticated: 1, remembered: 1, connected: 1, timeout: inquiry}
	s.size = uint32(unsafe.Sizeof(s))
	if inquiry > 0 {
		s.inquiry, s.unknown = 1, 1
	}
	var d btDevice
	d.size = uint32(unsafe.Sizeof(d))
	find := call(bluetoothAPI.NewProc("BluetoothFindFirstDevice"), uintptr(unsafe.Pointer(&s)), uintptr(unsafe.Pointer(&d)))
	if find == 0 {
		return nil
	}
	defer call(bluetoothAPI.NewProc("BluetoothFindDeviceClose"), find)
	for {
		out = append(out, rules.Nearby{Name: windows.UTF16ToString(d.name[:]), Address: formatMAC(d.address), Paired: d.authenticated != 0, Connected: d.connected != 0})
		d = btDevice{size: d.size}
		if call(bluetoothAPI.NewProc("BluetoothFindNextDevice"), find, uintptr(unsafe.Pointer(&d))) == 0 {
			return out
		}
	}
}

// answers asks a device over the air what it can do. Only one that is there says so; no pairing is
// needed and nobody sees anything of it.
func answers(address uint64) bool {
	var data windows.WSAData
	if windows.WSAStartup(0x202, &data) != nil {
		return false
	}
	defer windows.WSACleanup()
	const bluetoothNames, flushCache = 16, 0x1000
	l2cap := guid("{00000100-0000-1000-8000-00805F9B34FB}")
	q := windows.WSAQUERYSET{NameSpace: bluetoothNames, ServiceClassId: l2cap, Context: ptr("(" + formatMAC(address) + ")")}
	q.Size = uint32(unsafe.Sizeof(q))
	var find windows.Handle
	if windows.WSALookupServiceBegin(&q, flushCache, &find) != nil {
		return false
	}
	_ = windows.WSALookupServiceEnd(find)
	return true
}

// advertised tells of every Bluetooth LE device that announces itself until stop is called.
func (h *host) advertised(see func(rules.Nearby)) (stop func()) {
	a, done := &bluetooth.Adapter{}, make(chan struct{})
	h.scans.Lock() // one at a time
	go func() {
		defer h.scans.Unlock()
		defer close(done)
		runtime.LockOSThread()
		if err := a.Enable(); err != nil {
			h.log.Debug("no Bluetooth LE", "err", err)
			return
		}
		err := a.Scan(func(_ *bluetooth.Adapter, r bluetooth.ScanResult) {
			see(rules.Nearby{Name: r.LocalName(), Address: strings.ToUpper(r.Address.MAC.String())})
		})
		if err != nil {
			h.log.Debug("the Bluetooth LE search failed", "err", err)
		}
	}()
	return func() {
		stopped := false
		for range 50 {
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
			}
			if !stopped { // it may not have begun yet
				stopped = a.StopScan() == nil
			}
		}
	}
}

// --- Wi-Fi and internet -------------------------------------------------------------------------------------------

var wlanAPI = windows.NewLazySystemDLL("wlanapi.dll")

// wifiNow is the network this computer is on. Windows 11 tells no name while location is off; then
// only the adapter is known.
func wifiNow() (*rules.Nearby, windows.GUID) {
	client, adapters := wifiAdapters()
	defer closeWifi(client)
	for _, at := range adapters {
		if at.state != 1 { // connected
			continue
		}
		id := at.id
		var size uint32
		var now *struct {
			state, mode uint32
			profile     [256]uint16
			ssid        struct {
				n uint32
				b [32]byte
			}
			kind    uint32
			address [6]byte
		}
		const currentConnection = 7
		if call(wlanAPI.NewProc("WlanQueryInterface"), uintptr(client), uintptr(unsafe.Pointer(&id)), currentConnection, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&now)), 0) != 0 || now == nil {
			return nil, id
		}
		n := rules.Nearby{Name: string(now.ssid.b[:min(now.ssid.n, 32)]), Address: wifiAddress(now.address), Connected: true}
		call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(now)))
		return &n, id
	}
	return nil, windows.GUID{}
}

type wifiAdapter struct {
	id    windows.GUID
	about [256]uint16
	state uint32
}

// wifiAdapters opens Windows' Wi-Fi service, for closeWifi to close, and lists the adapters.
func wifiAdapters() (client windows.Handle, out []wifiAdapter) {
	var version uint32
	if wlanAPI.Load() != nil || call(wlanAPI.NewProc("WlanOpenHandle"), 2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&client))) != 0 {
		return 0, nil
	}
	var list *struct {
		count, index uint32
		first        [64]wifiAdapter
	}
	if call(wlanAPI.NewProc("WlanEnumInterfaces"), uintptr(client), 0, uintptr(unsafe.Pointer(&list))) != 0 || list == nil {
		return client, nil
	}
	defer call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(list)))
	for i := range min(list.count, 64) {
		out = append(out, list.first[i])
	}
	return client, out
}

func closeWifi(client windows.Handle) {
	if client != 0 {
		call(wlanAPI.NewProc("WlanCloseHandle"), uintptr(client), 0)
	}
}

func wifiAddress(b [6]byte) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
}

// scanFor is how long Windows wants a Wi-Fi adapter to take for a scan at most.
const scanFor = 4 * time.Second

// Networks implements core.Senser.
func (h *host) Networks() []rules.Nearby {
	client, adapters := wifiAdapters()
	defer closeWifi(client)
	scans := false
	for _, a := range adapters {
		id := a.id
		if code := call(wlanAPI.NewProc("WlanScan"), uintptr(client), uintptr(unsafe.Pointer(&id)), 0, 0, 0); code != 0 {
			h.log.Debug("no Wi-Fi scan", "code", code)
			continue
		}
		scans = true
	}
	if scans {
		time.Sleep(scanFor)
	}
	var out []rules.Nearby
	for _, a := range adapters {
		found, code := inRange(client, a.id)
		if code != 0 {
			h.log.Debug("the Wi-Fi networks in range aren't told", "code", code)
		}
		out = append(out, found...)
	}
	return out
}

// bss is WLAN_BSS_ENTRY.
type bss struct {
	ssid struct {
		n uint32
		b [32]byte
	}
	phy              uint32
	address          [6]byte
	kind, phyKind    uint32
	strength         int32
	quality          uint32
	inDomain         byte
	period           uint16
	beacon, received uint64
	can              uint16
	frequency        uint32
	rates            struct {
		n uint32
		r [126]uint16
	}
	moreAt, more uint32
}

// inRange lists what an adapter found when it last scanned, strongest first, and Windows' error
// code. Hidden networks have no name and are left out.
func inRange(client windows.Handle, adapter windows.GUID) ([]rules.Nearby, uintptr) {
	const anyKind = 3
	var list *struct {
		size, count uint32
		first       bss
	}
	if code := call(wlanAPI.NewProc("WlanGetNetworkBssList"), uintptr(client), uintptr(unsafe.Pointer(&adapter)), 0, anyKind, 0, 0, uintptr(unsafe.Pointer(&list))); code != 0 || list == nil {
		return nil, code
	}
	defer call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(list)))
	all := slices.Clone(unsafe.Slice(&list.first, list.count))
	slices.SortFunc(all, func(a, b bss) int { return int(b.strength) - int(a.strength) })
	var out []rules.Nearby
	for _, x := range all {
		if name := strings.TrimRight(string(x.ssid.b[:min(x.ssid.n, 32)]), "\x00"); name != "" {
			out = append(out, rules.Nearby{Name: name, Address: wifiAddress(x.address)})
		}
	}
	return out, 0
}

// networksHidden reports whether Windows refuses to tell the networks around, as Windows 11 does
// while location is off.
func networksHidden() bool {
	client, adapters := wifiAdapters()
	defer closeWifi(client)
	return slices.ContainsFunc(adapters, func(a wifiAdapter) bool {
		_, code := inRange(client, a.id)
		return code == uintptr(windows.ERROR_ACCESS_DENIED)
	})
}

// networks is INetworkListManager.
func networks() uintptr {
	const anywhere = 23 // CLSCTX_ALL
	var out uintptr
	if r := call(ole32.NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(guid("{DCB00C01-570F-4A9B-8D69-199FDBA5723B}"))), 0, anywhere, uintptr(unsafe.Pointer(guid("{DCB00000-570F-4A9B-8D69-199FDBA5723B}"))), uintptr(unsafe.Pointer(&out))); int32(r) < 0 {
		return 0
	}
	return out
}

// online reports whether Windows reached the internet. If it can't be asked, it counts as online.
func online() bool {
	list := networks()
	if list == 0 {
		return true
	}
	defer release(list)
	var yes int16
	return com(list, 11, uintptr(unsafe.Pointer(&yes))) != 0 || yes != 0 // get_IsConnectedToInternet
}

// wifiByNetwork is the name Windows gave the network of an adapter, which is that of the Wi-Fi
// unless somebody changed it.
func wifiByNetwork(adapter windows.GUID) *rules.Nearby {
	list := networks()
	if list == 0 {
		return nil
	}
	defer release(list)
	var each uintptr
	if com(list, 9, uintptr(unsafe.Pointer(&each))) != 0 || each == 0 { // GetNetworkConnections
		return nil
	}
	defer release(each)
	for {
		var link uintptr
		var n uint32
		if com(each, 8, 1, uintptr(unsafe.Pointer(&link)), uintptr(unsafe.Pointer(&n))) != 0 || link == 0 { // Next
			return nil
		}
		name, ok := func() (string, bool) {
			defer release(link)
			var id windows.GUID
			var network uintptr
			if com(link, 12, uintptr(unsafe.Pointer(&id))) != 0 || id != adapter || com(link, 7, uintptr(unsafe.Pointer(&network))) != 0 || network == 0 { // GetAdapterId, GetNetwork
				return "", false
			}
			defer release(network)
			var text *uint16
			if com(network, 7, uintptr(unsafe.Pointer(&text))) != 0 || text == nil { // GetName
				return "", false
			}
			defer call(oleaut32.NewProc("SysFreeString"), uintptr(unsafe.Pointer(text)))
			return windows.UTF16PtrToString(text), true
		}()
		if ok {
			return &rules.Nearby{Name: name, Connected: true}
		}
	}
}

// triggerFacts say which triggers this computer can notice.
func triggerFacts(cannot func(ok bool, feature, reason string)) {
	radio := hasBluetooth()
	for _, kind := range []string{rules.BluetoothConnected, rules.BluetoothSeen} {
		cannot(radio, "trigger."+kind, "This computer has no Bluetooth, or it is off")
	}
	cannot(wlanAPI.Load() == nil, "trigger."+rules.OnWifi, "This computer has no Wi-Fi")
	if wlanAPI.Load() != nil {
		cannot(false, "trigger."+rules.WifiSeen, "This computer has no Wi-Fi")
	} else {
		cannot(!networksHidden(), "trigger."+rules.WifiSeen, "Windows tells the networks around only while location is on (Settings, Privacy & security, Location)")
	}
	cannot(true, "trigger."+rules.Charging, "")
	cannot(true, "trigger."+rules.NoInternet, "")
}
