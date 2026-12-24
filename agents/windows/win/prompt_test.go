package win

import (
	"strings"
	"testing"
)

func TestPromptScript(t *testing.T) {
	if s := promptScript("themis@Zoë-s-PC"); !strings.Contains(s, " themis@Zoë-s-PC\"") {
		t.Error(s)
	}
	for _, bad := range []string{"", "a@$(calc)", "a@b\"; calc; \"", "a@b`", "a@b\ncalc"} {
		if s := promptScript(bad); !strings.Contains(s, " admin@device\"") {
			t.Errorf("%q got into the script: %s", bad, s)
		}
	}
}
