package version

import (
	"strconv"
	"strings"
)

// MinAgent is the oldest agent this server still serves (bundle v2).
// MinServer below is what agents send: the oldest server they can use.
var MinAgent = "d26.12.210000"

// Number turns "<letter>YY.MM.DDHHmm" into a comparable number; -1 if malformed.
// Development builds ("…-dev") compare as newest.
func Number(v string) int64 {
	if strings.HasSuffix(v, "-dev") {
		return 1<<62 - 1
	}
	if len(v) > 0 && v[0] >= 'a' && v[0] <= 'z' {
		v = v[1:]
	}
	p := strings.Split(v, ".")
	if len(p) != 3 {
		return -1
	}
	var n int64
	for i, s := range p {
		x, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return -1
		}
		// The last part has six digits: day, hour and minute.
		n = n*[3]int64{1, 100, 1_000_000}[i] + x
	}
	return n
}

// Handshake is the result of comparing versions with an agent.
type Handshake struct {
	Server       string `json:"server"`
	MinAgent     string `json:"minAgent"`
	UpdateAgent  bool   `json:"updateAgent"`  // agent shows "update required" and may still reach the update endpoint
	UpdateServer bool   `json:"updateServer"` // agent shows "server needs updating"
	BankedNow    bool   `json:"bankedNow" doc:"This server takes bankedSeconds in the report of who uses the device"`
	UsedNow      bool   `json:"usedNow" doc:"This server takes usedSeconds in that report"`
	TriggersNow  bool   `json:"triggersNow" doc:"This server takes activePolicies in that report"`
	TriggersMet  bool   `json:"triggersMet" doc:"This server takes metTriggers in that report"`
	VolumeNow    bool   `json:"volumeNow" doc:"This server takes volumeMax and headphones in that report"`
	AppTimes     bool   `json:"appTimes" doc:"This server takes events of the type app_time"`
}

// Check compares an agent's version and the oldest server it supports with this server.
func Check(agent, agentMinServer string) Handshake {
	h := Handshake{Server: Version, MinAgent: MinAgent, BankedNow: true, UsedNow: true, VolumeNow: true, TriggersNow: true, TriggersMet: true, AppTimes: true}
	h.UpdateAgent = Number(agent) < Number(MinAgent)
	h.UpdateServer = agentMinServer != "" && Number(Version) < Number(agentMinServer)
	return h
}
