package win

// proc is a running program, as far as suspending it goes.
type proc struct {
	parent uint32
	born   int64
	may    bool // the rules keep it closed now, and it is no part of Windows
	view   bool // a web view, which does what the program that shows it does
}

// parentOf is the process that started another, unless its number belongs to a newer one by now.
func parentOf(all map[uint32]proc, pid uint32) uint32 {
	x := all[pid]
	if up, ok := all[x.parent]; !ok || x.parent == pid || up.born == 0 || up.born > x.born {
		return 0
	}
	return x.parent
}

// showsIn is the program that a web view belongs to, or 0.
func showsIn(all map[uint32]proc, pid uint32) uint32 {
	for range 16 {
		if pid = parentOf(all, pid); pid == 0 || !all[pid].view {
			return pid
		}
	}
	return 0
}

// toSuspend picks what to suspend: programs with a window, and what they started.
func toSuspend(all map[uint32]proc, windows map[uint32]bool) map[uint32]bool {
	out := map[uint32]bool{}
	for pid, x := range all {
		if !x.may || x.view {
			continue
		}
		at := pid
		for range 32 {
			if windows[at] && all[at].may {
				out[pid] = true
				break
			}
			if at = parentOf(all, at); at == 0 {
				break
			}
		}
	}
	for pid, x := range all {
		if x.view && out[showsIn(all, pid)] {
			out[pid] = true
		}
	}
	return out
}
