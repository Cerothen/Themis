package win

import (
	"maps"
	"slices"
	"testing"
)

func TestToSuspend(t *testing.T) {
	all := map[uint32]proc{
		1:  {born: 1},                          // the desktop
		10: {parent: 1, born: 10, may: true},   // a launcher
		11: {parent: 10, born: 11, may: true},  // its helper without a window
		12: {parent: 10, born: 12},             // something in between that stays
		13: {parent: 12, born: 13, may: true},  // the game
		20: {parent: 1, born: 20},              // an allowed program
		21: {parent: 20, born: 21, may: true},  // what it runs, without a window
		22: {parent: 20, born: 22, view: true}, // its web view
		30: {parent: 1, born: 30, may: true},   // in the background, without a window
		40: {parent: 1, born: 40, may: true},   // shows pages
		41: {parent: 40, born: 41, view: true}, // in this web view
		42: {parent: 41, born: 42, view: true}, // and its parts
		50: {parent: 10, born: 5, may: true},   // older than 10: its parent's number was used again
		60: {parent: 60, born: 60, may: true},  // its own parent
		70: {parent: 99, born: 70, view: true}, // nobody's
	}
	got := slices.Sorted(maps.Keys(toSuspend(all, map[uint32]bool{1: true, 10: true, 20: true, 40: true})))
	if want := []uint32{10, 11, 13, 40, 41, 42}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
