module github.com/Cerothen/themis/agents/windows

go 1.26.0

require (
	github.com/Cerothen/themis/shared/screentime v0.0.0
	github.com/Microsoft/go-winio v0.6.4
	github.com/UserExistsError/conpty v0.1.4
	github.com/coder/websocket v1.8.16
	github.com/google/uuid v1.6.0
	github.com/miekg/dns v1.1.74
	github.com/wailsapp/go-webview2 v1.0.23
	golang.org/x/sys v0.51.0
	tinygo.org/x/bluetooth v0.17.0
)

require (
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	github.com/jchv/go-winloader v0.0.0-20210711035445-715c2860da7e // indirect
	github.com/saltosystems/winrt-go v0.0.0-20261015065339-8ef619c103a3 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	github.com/soypat/cyw43439 v0.2.0 // indirect
	github.com/soypat/lneto v0.4.0 // indirect
	github.com/soypat/seqs v0.0.0-20260125140838-2c1c6b1bd69e // indirect
	github.com/tinygo-org/cbgo v0.1.0 // indirect
	github.com/tinygo-org/pio v0.3.0 // indirect
	golang.org/x/exp v0.0.0-20260727155853-b88d891fe743 // indirect
	golang.org/x/net v0.63.0 // indirect
	tinygo.org/x/espradio v0.5.0 // indirect
)

replace github.com/Cerothen/themis/shared/screentime => ../../shared/screentime
