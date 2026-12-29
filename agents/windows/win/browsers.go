package win

// Browsers whose address bar can be read, and how people call them.
var browsers = map[string]string{"chrome.exe": "Chrome", "msedge.exe": "Edge", "firefox.exe": "Firefox", "brave.exe": "Brave", "opera.exe": "Opera", "vivaldi.exe": "Vivaldi", "chromium.exe": "Chromium"}

// playsAlone reports whether a program goes on by itself like a game, so that keeping the screen on
// doesn't show that somebody watches. listed is what Game Bar's list says. That list is the
// account's own, so a child could add a browser to watch for free: a browser never counts.
func playsAlone(name string, listed bool) bool { return listed && browsers[name] == "" }
