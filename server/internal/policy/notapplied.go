package policy

import (
	"slices"
	"sort"

	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// Reason codes for parts of a policy a device cannot enforce.
const (
	ReasonOSVersion         = "os_version"
	ReasonControlTier       = "control_tier"
	ReasonAgentVersion      = "agent_version"
	ReasonOSUnsupported     = "os_unsupported"
	ReasonHardwareMissing   = "hardware_missing"
	ReasonPermissionMissing = "permission_missing"
	ReasonNotReported       = "not_reported"
)

var reasons = []string{ReasonOSVersion, ReasonControlTier, ReasonAgentVersion, ReasonOSUnsupported, ReasonHardwareMissing, ReasonPermissionMissing, ReasonNotReported}

// Capability is what a device reported for one feature.
type Capability struct {
	Available bool
	Reason    string
}

// DeviceCaps is what is known about the device.
type DeviceCaps struct {
	OS       string
	SDK      int
	Tier     string
	Reported map[string]Capability // empty: nothing reported yet
}

// NotApplied is one wanted part of the policy this device cannot enforce.
type NotApplied struct {
	What    string  `json:"what"`
	Feature string  `json:"feature"`
	Reason  string  `json:"reason"`
	NeedSDK int     `json:"needSdk,omitempty"`
	Need    string  `json:"needTier,omitempty"`
	Source  *Source `json:"source,omitempty"`
}

type want struct {
	what, feature string
	src           *Source
}

// active is whether a setting value asks the device to do something.
func active(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int:
		return x > 0
	case float64:
		return x > 0
	case string:
		return !slices.Contains([]string{"", "off", "allow", "unrestricted", "schedule", "both"}, x)
	}
	return false
}

// NotAppliedFor lists the parts of e that the device cannot enforce, using
// the capability matrix and what the device reported.
func NotAppliedFor(e Effective, spec policyspec.Spec, m capabilities.Matrix, caps DeviceCaps) []NotApplied {
	var ws []want
	keys := make([]string, 0, len(e.Settings))
	for k := range e.Settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	feat := map[string]policyspec.Setting{}
	for _, s := range spec.Settings {
		feat[s.Key] = s
	}
	for _, k := range keys {
		v := e.Settings[k]
		if s := feat[k]; s.Feature != "" && active(v.Value) {
			src := v.Source
			ws = append(ws, want{s.Name, s.Feature, &src})
		}
	}
	hwFeature := map[string]policyspec.HardwareFeature{}
	for _, h := range spec.Hardware {
		if h.OS == caps.OS {
			hwFeature[h.ID] = h
		}
	}
	ids := make([]string, 0, len(hwFeature))
	for id := range hwFeature {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		d, ok := e.Hardware[id]
		if !ok {
			d = e.Hardware["*"]
		}
		if d.Action == "block" {
			ws = append(ws, want{"Block " + hwFeature[id].Name, hwFeature[id].Feature, d.Source})
		}
	}
	for _, w := range e.Wifi {
		src := w.Source
		f := "wifi.block"
		if w.Action == "add" {
			f = "wifi.provision"
		}
		ws = append(ws, want{"Wi-Fi " + w.SSID, f, &src})
	}
	if len(e.Domains) > 0 {
		src := e.Domains[0].Source
		ws = append(ws, want{"Domain groups", "connectivity.dns_filter", &src})
	}
	if len(e.Phones) > 0 {
		src := e.Phones[0].Source
		ws = append(ws, want{"Phone groups", "calls.outgoing_rules", &src})
	}
	if len(e.Places) > 0 {
		src := e.Places[0].Source
		ws = append(ws, want{"Place alerts", "places.geofence", &src})
	}
	for _, s := range e.Segments {
		if s.Mode == "time_limited" || s.Mode == "no_access" {
			ws = append(ws, want{"Schedules", "blocking.time_limits", s.Source})
			break
		}
	}

	tierOrder := map[string]int{}
	for _, t := range m.Tiers {
		tierOrder[t.ID] = t.Order
	}
	byID := map[string]capabilities.Feature{}
	for _, f := range m.Features {
		byID[f.ID] = f
	}
	var out []NotApplied
	seen := map[string]bool{}
	for _, w := range ws {
		if seen[w.what+"|"+w.feature] {
			continue
		}
		seen[w.what+"|"+w.feature] = true
		f, ok := byID[w.feature]
		if !ok {
			continue
		}
		na := NotApplied{What: w.what, Feature: w.feature, Source: w.src}
		if r := matrixReason(f, caps, tierOrder, &na); r != "" {
			na.Reason = r
			out = append(out, na)
			continue
		}
		if len(caps.Reported) == 0 {
			na.Reason = ReasonNotReported
			out = append(out, na)
			continue
		}
		if c, ok := caps.Reported[w.feature]; ok && !c.Available {
			na.Reason = ReasonPermissionMissing
			if slices.Contains(reasons, c.Reason) {
				na.Reason = c.Reason
			}
			out = append(out, na)
		}
	}
	return out
}

func matrixReason(f capabilities.Feature, caps DeviceCaps, tiers map[string]int, na *NotApplied) string {
	if caps.OS != "android" {
		var ps *capabilities.PlatformSupport
		switch caps.OS {
		case "ios":
			ps = &f.IOS
		case "windows":
			ps = f.Windows
		case "macos":
			ps = f.MacOS
		}
		if ps == nil || ps.Support == "none" || ps.Support == "" {
			return ReasonOSUnsupported
		}
		return ""
	}
	if len(f.Android.Mechanisms) == 0 {
		return ReasonOSUnsupported
	}
	sdkOK, best := false, ""
	for _, mech := range f.Android.Mechanisms {
		fits := caps.SDK == 0 || (caps.SDK >= mech.MinSdk && (mech.MaxSdk == 0 || caps.SDK <= mech.MaxSdk))
		if !fits {
			if na.NeedSDK == 0 || mech.MinSdk < na.NeedSDK {
				na.NeedSDK = mech.MinSdk
			}
			continue
		}
		sdkOK = true
		if caps.Tier == "" || tiers[caps.Tier] >= tiers[mech.Tier] {
			na.NeedSDK = 0
			return ""
		}
		if best == "" || tiers[mech.Tier] < tiers[best] {
			best = mech.Tier
		}
	}
	if !sdkOK {
		return ReasonOSVersion
	}
	na.NeedSDK, na.Need = 0, best
	return ReasonControlTier
}
