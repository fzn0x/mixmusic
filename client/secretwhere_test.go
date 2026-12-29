package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestSecretWhereTexts checks that each place of keeping a sign-in reads
// as that place in English, and that only the Linux fallback says it isn't
// encrypted.
func TestSecretWhereTexts(t *testing.T) {
	en := locales.In("en")
	for place, want := range map[string]string{
		"windows":     "Windows Credential Manager",
		"windowsfile": "sealed for your Windows account",
		"macos":       "macOS Keychain",
		"linux":       "keyring",
		"file":        "only you can read, not encrypted",
		"android":     "Android",
		"ios":         "iOS Keychain",
		"other":       "only you can read",
	} {
		got := en.SecretWhere(place)
		if !strings.Contains(got, want) {
			t.Errorf("SecretWhere(%q) = %q, want it to hold %q", place, got, want)
		}
		if strings.Contains(got, "not encrypted") != (place == "file") {
			t.Errorf("SecretWhere(%q) = %q: says \"not encrypted\" where it shouldn't, or not where it should", place, got)
		}
	}
	for place, want := range map[string]bool{"macos": true, "other": false} {
		if got := strings.Contains(en.AccountSettingsYouTubeRenewAsk("Chrome", place), "macOS may ask"); got != want {
			t.Errorf("RenewAsk on %q mentions macOS's password: %v, want %v", place, got, want)
		}
	}
	for _, s := range []string{
		en.AccountSettingsLastfmHint(en.SecretWhere("file")),
		en.ListenBrainzSettingsHint(en.SecretWhere("file")),
		en.LibrefmSettingsHint(en.SecretWhere("file")),
	} {
		if strings.Contains(s, "credential store") {
			t.Errorf("%q promises the credential store on a system without one", s)
		}
	}
}
