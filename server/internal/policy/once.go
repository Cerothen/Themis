package policy

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type stretch struct{ from, to int64 }

// Once counts time that a child used on several devices at the same moment only once: what a device
// used while another did loses those seconds. The device first keeps all of its own, then the others
// by their id. An entry stands for the seconds that end at its time, and stays when nothing is left
// of it, for it still says when the child used something. The order of the list stays too.
func Once(list []Used, first string) []Used {
	out := slices.Clone(list)
	windows := map[string]map[string][]int{} // by window and device
	for i, u := range out {
		if u.Kind != "used" || u.Device == "" {
			continue
		}
		ref := strings.TrimPrefix(u.Ref, "extra/")
		if windows[ref] == nil {
			windows[ref] = map[string][]int{}
		}
		windows[ref][u.Device] = append(windows[ref][u.Device], i)
	}
	for _, used := range windows {
		if len(used) < 2 {
			continue
		}
		devices := make([]string, 0, len(used))
		for d := range used {
			devices = append(devices, d)
		}
		slices.SortFunc(devices, func(a, b string) int {
			if a == first || b == first {
				return cmp.Compare(btoi(b == first), btoi(a == first))
			}
			return cmp.Compare(a, b)
		})
		var taken []stretch // in order, none touching another
		for _, d := range devices {
			own := make([]stretch, 0, len(used[d]))
			for _, i := range used[d] {
				u := &out[i]
				s := stretch{u.At.Unix() - u.Seconds, u.At.Unix()}
				own = append(own, s)
				at, _ := slices.BinarySearchFunc(taken, s.from, func(t stretch, from int64) int { return cmp.Compare(t.to, from) })
				for ; at < len(taken) && taken[at].from < s.to; at++ {
					u.Seconds -= max(min(taken[at].to, s.to)-max(taken[at].from, s.from), 0)
				}
			}
			taken = join(append(taken, own...))
		}
	}
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func join(all []stretch) []stretch {
	slices.SortFunc(all, func(a, b stretch) int { return cmp.Compare(a.from, b.from) })
	var out []stretch
	for _, s := range all {
		if n := len(out); n > 0 && s.from <= out[n-1].to {
			out[n-1].to = max(out[n-1].to, s.to)
		} else {
			out = append(out, s)
		}
	}
	return out
}

// Shared are the totals per window that a device adds to its own entries: all other devices' and the
// parents'. After time was granted they are per 10 minutes, for that ends when the device isn't used
// for a while.
func Shared(list []Used, device string) []Used {
	granted := slices.ContainsFunc(list, func(u Used) bool { return u.Kind == "granted" })
	type key struct {
		ref, kind string
		step      int64
	}
	at := map[key]int{}
	out := []Used{}
	for _, u := range Once(list, device) {
		if u.Device == device {
			continue
		}
		k := key{ref: u.Ref, kind: u.Kind}
		if granted {
			k.step = u.At.Unix() / int64(10*time.Minute/time.Second)
		}
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			out = append(out, Used{Kind: u.Kind, Ref: u.Ref, Seconds: u.Seconds, At: u.At})
			continue
		}
		out[i].Seconds += u.Seconds
		if u.At.After(out[i].At) {
			out[i].At = u.At
		}
	}
	slices.SortFunc(out, func(a, b Used) int {
		return cmp.Or(cmp.Compare(a.Ref, b.Ref), cmp.Compare(a.Kind, b.Kind), a.At.Compare(b.At))
	})
	return out
}
