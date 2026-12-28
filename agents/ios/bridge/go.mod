module github.com/Cerothen/themis/agents/ios/bridge

go 1.26.0

require github.com/Cerothen/themis/agents/windows v0.0.0

require (
	github.com/Cerothen/themis/shared/screentime v0.0.0 // indirect
	github.com/coder/websocket v1.8.16 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/miekg/dns v1.1.74 // indirect
	golang.org/x/mobile v0.0.0-20261210021432-8278c22f72ca // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
)

replace github.com/Cerothen/themis/agents/windows => ../../windows

tool (
	golang.org/x/mobile/cmd/gobind
	golang.org/x/mobile/cmd/gomobile
)

replace github.com/Cerothen/themis/shared/screentime => ../../../shared/screentime
