package games

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
)

// ecmaVersions are the JavaScript versions a manifest can ask for and the first Chrome with all of
// each. What a device offers follows the engine of its web view, not its Android version.
// Agents on other engines need a table of their own.
var ecmaVersions = []struct{ Year, Chrome int }{
	{2019, 73}, {2020, 80}, {2021, 85}, {2022, 94}, {2023, 110}, {2024, 119}, {2025, 136},
}

const (
	// OldestEcma needs nothing: every device gets these games.
	OldestEcma = 2018
	// DefaultEcma is meant by a 3.x manifest that doesn't say.
	DefaultEcma = 2022
)

// MinChrome is the first Chrome version that runs a game written for an ECMAScript year; 0 is any.
func MinChrome(year int) int {
	for _, v := range ecmaVersions {
		if v.Year >= year && year > OldestEcma {
			return v.Chrome
		}
	}
	return 0
}

var ecmaRe = regexp.MustCompile(`(?i)^\s*(?:es|ecmascript)?\s*(\d{1,4})\s*$`)

// ecmaVersion reads a year (2022, "ES2022") or an edition (13), and gives a known year.
func (r raw) ecmaVersion(def int) int {
	b, ok := r.keys["ecmaVersion"]
	if !ok || string(b) == "null" {
		return def
	}
	var text string
	if json.Unmarshal(b, &text) != nil {
		var n float64
		if json.Unmarshal(b, &n) == nil && n == math.Trunc(n) && n > 0 && n < 10000 {
			text = strconv.Itoa(int(n))
		}
	}
	m := ecmaRe.FindStringSubmatch(text)
	if m == nil {
		r.note("ecmaVersion: %s is not a year such as 2022; %d is used", cut(string(b), 40), def)
		return def
	}
	year, _ := strconv.Atoi(m[1])
	if year < 100 {
		year += 2009 // ES6 came out in 2015
	}
	newest := ecmaVersions[len(ecmaVersions)-1].Year
	switch {
	case year < OldestEcma:
		return OldestEcma
	case year > newest:
		r.note("ecmaVersion: %d is newer than this server knows; %d is used", year, newest)
		return newest
	}
	return year
}
