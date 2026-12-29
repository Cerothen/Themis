package win

import "testing"

// A child can write any program into the list of games that Windows keeps for their account.
func TestBrowserIsNoGame(t *testing.T) {
	if !playsAlone("minecraft.exe", true) || playsAlone("minecraft.exe", false) || playsAlone("chrome.exe", true) {
		t.Error("what counts as a game is wrong")
	}
}
