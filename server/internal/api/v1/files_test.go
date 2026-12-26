package v1

import "testing"

func TestDevicePaths(t *testing.T) {
	for _, p := range []string{"/", "/storage/emulated/0", "C:/", "/C:/", "c:/test/Testing", "/C:/Users"} {
		if got, err := cleanPath(p); err != nil || got != p {
			t.Errorf("%q: %q, %v", p, got, err)
		}
	}
	for _, p := range []string{"", "Users", "C:Users", "/a/../b", "C:/../b", "/C:/a/..", "C://a", "C:/a/", "//nas/share", "C:/a\x00"} {
		if _, err := cleanPath(p); err == nil {
			t.Errorf("%q is accepted", p)
		}
	}
}
