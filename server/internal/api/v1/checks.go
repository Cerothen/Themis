package v1

import (
	"fmt"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// problems collects what is wrong with an item, field by field, so the web app
// can mark each field. A message is a short code that the web app translates
// (locales err.*); the location is the JSON path under body.
type problems []error

func (p *problems) add(code, field string, a ...any) {
	*p = append(*p, &huma.ErrorDetail{Location: "body." + fmt.Sprintf(field, a...), Message: code})
}

func (p problems) err() error {
	if len(p) == 0 {
		return nil
	}
	return huma.Error422UnprocessableEntity("invalid", p...)
}

// fieldError is a single problem.
func fieldError(field, code string) error {
	var p problems
	p.add(code, "%s", field)
	return p.err()
}

// checkItems puts the fields an action doesn't use back to nothing, so changing
// one's mind in the editor never blocks a save, and reports what is missing.
func checkItems(items []PolicyItem, pr *problems) {
	seen := map[string]bool{}
	for i := range items {
		it := &items[i]
		var id *string
		var actions []string
		switch it.Kind {
		case "software":
			id, actions = it.SoftwareGroupID, []string{"schedule", "allow", "deny", "limit"}
		case "hardware":
			id = it.HardwareGroupID
		case "wifi":
			id = it.WifiGroupID
		case "schedule":
			id = it.ScheduleID
		case "domain":
			id, actions = it.DomainGroupID, []string{"allow", "deny"}
		case "phone":
			id, actions = it.PhoneGroupID, []string{"allow", "deny"}
		case "place":
			id, actions = it.PlaceID, []string{"arrive", "leave", "both"}
		}
		if actions == nil {
			it.Action = ""
		}
		if it.Action != "limit" {
			it.LimitMinutes = 0
		} else if it.LimitMinutes < 1 {
			pr.add("limit_minutes", "items[%d].limitMinutes", i)
		}
		if id == nil {
			pr.add("required", "items[%d]", i)
			continue
		}
		if seen[it.Kind+*id] {
			pr.add("duplicate", "items[%d]", i)
		}
		seen[it.Kind+*id] = true
		if actions != nil && !slices.Contains(actions, it.Action) {
			pr.add("choose_action", "items[%d].action", i)
		}
	}
}

func checkWindows(ws []Window, pr *problems) {
	for i := range ws {
		w := &ws[i]
		if w.Mode != "time_limited" {
			w.LimitMinutes, w.AllowBank = 0, false
		} else if w.LimitMinutes < 1 && !w.EarningAllowed && !w.AllowBank {
			pr.add("window_limit", "windows[%d].limitMinutes", i)
		}
		if w.Mode == "no_access" {
			w.EarningAllowed = false
		} else {
			w.LockStatusBar, w.SoftwareGroupID = false, nil
		}
		if !w.EarningAllowed {
			w.EarningID = nil
		} else if w.EarningID == nil {
			pr.add("choose_earning", "windows[%d].earningId", i)
		}
	}
}

// checkNames trims a list's texts and reports empty and repeated ones.
func checkNames(n int, at func(int) *string, field string, pr *problems) {
	seen := map[string]bool{}
	for i := range n {
		v := at(i)
		*v = strings.TrimSpace(*v)
		key := strings.ToLower(*v)
		switch {
		case key == "":
			pr.add("required", field, i)
		case seen[key]:
			pr.add("duplicate", field, i)
		}
		seen[key] = true
	}
}
