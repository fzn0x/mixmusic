package app

import "testing"

func TestSecretWhereOn(t *testing.T) {
	for _, c := range []struct {
		goos   string
		stored bool
		want   string
	}{
		{"windows", true, secretWindows},
		{"windows", false, secretWindowsFile},
		{"darwin", true, secretMacOS},
		{"darwin", false, secretMacOS},
		{"linux", true, secretLinux},
		{"linux", false, secretFile},
		{"android", true, secretAndroid},
		{"ios", true, secretIOS},
	} {
		if got := secretWhereOn(c.goos, c.stored); got != c.want {
			t.Errorf("secretWhereOn(%q, %v) = %q, want %q", c.goos, c.stored, got, c.want)
		}
	}
}

func TestPasswordPromptOn(t *testing.T) {
	for goos, want := range map[string]bool{"darwin": true, "windows": false, "linux": false, "android": false, "ios": false} {
		if got := passwordPromptOn(goos); got != want {
			t.Errorf("passwordPromptOn(%q) = %v, want %v", goos, got, want)
		}
	}
}
