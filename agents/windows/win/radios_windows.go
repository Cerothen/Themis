package win

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// radioEvery is how often to see whether Wi-Fi and Bluetooth are as the rules want them. Windows has
// no lock for either switch.
const radioEvery = 3 * time.Second

// keepRadios sets them back until stop is closed.
func (h *host) keepRadios(stop <-chan struct{}) {
	t := time.NewTicker(radioEvery)
	defer t.Stop()
	last := map[string]string{}
	tell := func(what, said string, err error) {
		if err != nil {
			said = err.Error()
		}
		if said != last[what] && said != "" {
			h.log.Info(what+" by the rules", "result", said)
		}
		last[what] = said
	}
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		h.mu.Lock()
		p := h.plan
		h.mu.Unlock()
		if p == nil {
			continue
		}
		if p.Radios.WifiOn {
			said, err := wifiOn()
			tell("Wi-Fi", said, err)
		}
		// Only a program in the account in front may switch Bluetooth.
		if p.Radios.Bluetooth != "" && p.Seat.Account != "" {
			said := ""
			err := h.ask(p.Seat, "bluetooth", p.Radios.Bluetooth == "on", &said)
			tell("Bluetooth", said, err)
		}
	}
}

// phyRadio is WLAN_PHY_RADIO_STATE; 1 is on and 2 is off.
type phyRadio struct{ index, software, hardware uint32 }

// wifiOn turns on every Wi-Fi adapter that was turned off in Windows, also by airplane mode.
func wifiOn() (said string, err error) {
	client, adapters := wifiAdapters()
	defer closeWifi(client)
	const radioState = 4 // wlan_intf_opcode_radio_state
	for _, a := range adapters {
		id := a.id
		var size uint32
		var now *struct {
			count uint32
			first [64]phyRadio
		}
		if call(wlanAPI.NewProc("WlanQueryInterface"), uintptr(client), uintptr(unsafe.Pointer(&id)), radioState, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&now)), 0) != 0 || now == nil {
			continue
		}
		for _, r := range now.first[:min(now.count, 64)] {
			if r.software != 2 {
				continue
			}
			r.software = 1
			if code := call(wlanAPI.NewProc("WlanSetInterface"), uintptr(client), uintptr(unsafe.Pointer(&id)), radioState, unsafe.Sizeof(r), uintptr(unsafe.Pointer(&r)), 0); code != 0 {
				err = fmt.Errorf("it can't be turned on: %w", syscall.Errno(code))
			} else {
				said = "turned on"
			}
		}
		call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(now)))
	}
	return said, err
}

// --- Bluetooth, through Windows.Devices.Radios ---------------------------------------------------------------

var roAPI = windows.NewLazySystemDLL("combase.dll")

// bluetoothSwitch turns Bluetooth on or off beside the helper's other work, which must not wait for it.
type bluetoothSwitch struct {
	mu   sync.Mutex
	busy bool
	said string
	err  error
}

// keep starts a look and returns what came of the one before.
func (b *bluetoothSwitch) keep(on bool) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.busy {
		b.busy = true
		go func() {
			said, err := bluetoothTo(on)
			b.mu.Lock()
			defer b.mu.Unlock()
			b.busy, b.said, b.err = false, said, err
		}()
	}
	return b.said, b.err
}

// bluetoothTo turns every Bluetooth radio on or off that isn't already.
func bluetoothTo(on bool) (said string, err error) {
	inCOM(func() { said, err = switchBluetooth(on) })
	return said, err
}

func switchBluetooth(on bool) (said string, err error) {
	const class = "Windows.Devices.Radios.Radio"
	var name, factory uintptr
	if r := call(roAPI.NewProc("WindowsCreateString"), uintptr(unsafe.Pointer(ptr(class))), uintptr(len(class)), uintptr(unsafe.Pointer(&name))); r != 0 || name == 0 {
		return "", errors.New("this Windows can't switch Bluetooth")
	}
	defer call(roAPI.NewProc("WindowsDeleteString"), name)
	statics := guid("{5FB6A12E-67CB-46AE-AAE9-65919F86EFF4}") // IRadioStatics
	if r := call(roAPI.NewProc("RoGetActivationFactory"), name, uintptr(unsafe.Pointer(statics)), uintptr(unsafe.Pointer(&factory))); r != 0 || factory == 0 {
		return "", fmt.Errorf("this Windows can't switch Bluetooth (%#x)", uint32(r))
	}
	defer release(factory)
	var access uint32
	var op uintptr
	if com(factory, 9, uintptr(unsafe.Pointer(&op))) == 0 { // RequestAccessAsync; SetStateAsync says whether it helped
		_ = finished(op, func() { com(op, 8, uintptr(unsafe.Pointer(&access))) })
		release(op)
	}
	var list uintptr
	op = 0
	if r := com(factory, 6, uintptr(unsafe.Pointer(&op))); r != 0 { // GetRadiosAsync
		return "", fmt.Errorf("Windows doesn't list its radios (%#x)", uint32(r))
	}
	defer release(op)
	if err := finished(op, func() { com(op, 8, uintptr(unsafe.Pointer(&list))) }); err != nil || list == 0 {
		return "", errors.Join(errors.New("Windows doesn't list its radios"), err)
	}
	defer release(list)
	var n uint32
	com(list, 7, uintptr(unsafe.Pointer(&n))) // IVectorView.Size
	const isBluetooth, stateOn, stateOff, allowed = 3, 1, 2, 1
	want, word := uint32(stateOff), "turned off"
	if on {
		want, word = stateOn, "turned on"
	}
	for i := range n {
		var radio uintptr
		if com(list, 6, uintptr(i), uintptr(unsafe.Pointer(&radio))) != 0 || radio == 0 { // GetAt
			continue
		}
		var kind, state uint32
		com(radio, 11, uintptr(unsafe.Pointer(&kind))) // IRadio.Kind
		com(radio, 9, uintptr(unsafe.Pointer(&state))) // IRadio.State; 3 is disabled in the device manager
		if kind == isBluetooth && state != want && (state == stateOn || state == stateOff) {
			var set uintptr
			var answer uint32
			r := com(radio, 6, uintptr(want), uintptr(unsafe.Pointer(&set))) // SetStateAsync
			if r == 0 {
				e := finished(set, func() { com(set, 8, uintptr(unsafe.Pointer(&answer))) })
				release(set)
				if e == nil && answer == allowed {
					said = word
				} else {
					err = errors.Join(fmt.Errorf("Windows refused to switch Bluetooth (%d)", answer), e)
				}
			} else {
				err = fmt.Errorf("Windows refused to switch Bluetooth (%#x)", uint32(r))
			}
		}
		release(radio)
	}
	return said, err
}

// finished waits for an IAsyncOperation and calls result when it worked out.
func finished(op uintptr, result func()) error {
	var info uintptr
	if com(op, 0, uintptr(unsafe.Pointer(guid("{00000036-0000-0000-C000-000000000046}"))), uintptr(unsafe.Pointer(&info))) != 0 || info == 0 { // IAsyncInfo
		return errors.New("no answer")
	}
	defer release(info)
	for range 100 {
		var status uint32
		com(info, 7, uintptr(unsafe.Pointer(&status)))
		switch status {
		case 0: // still going on
			time.Sleep(100 * time.Millisecond)
			continue
		case 1:
			result()
			return nil
		}
		return fmt.Errorf("it ended with status %d", status)
	}
	com(info, 9) // Cancel
	return errors.New("it took too long")
}
