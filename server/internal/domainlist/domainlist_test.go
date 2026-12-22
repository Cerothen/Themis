package domainlist

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for format, in := range map[string]string{
		"plain":   "# list\nB.example.com\na.example.com # why\nnot a domain\n1.2.3.4\n",
		"hosts":   "0.0.0.0 b.example.com a.example.com\n127.0.0.1 localhost\n# c.example.com\n",
		"adblock": "! title\n||a.example.com^\n||b.example.com^\n||c.example.com^$third-party\n@@||d.example.com^\n",
	} {
		got, err := Parse([]byte(in), format)
		if err != nil || !slices.Equal(got, []string{"a.example.com", "b.example.com"}) {
			t.Errorf("%s: %v %v", format, got, err)
		}
	}
	dir := t.TempDir()
	hash, err := Save(dir, []string{"a.example.com"})
	if err != nil || !IsHash(hash) {
		t.Fatal(hash, err)
	}
	if l, err := Load(dir, hash); err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
}
