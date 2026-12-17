package match

import "testing"

func TestVersionTitle(t *testing.T) {
	for in, want := range map[string]string{
		"La La Lost You (Acoustic Version)": "La La Lost You (Acoustic Version)",
		"La La Lost You - Acoustic Version": "La La Lost You - Acoustic Version",
		"Song (Sped Up)":                    "Song (Sped Up)",
		"Song (Sped Up Version)":            "Song (Sped Up Version)",
		"Song (Live) [Official Video]":      "Song (Live)",
		"Song (Live Edit) [Official Video]": "Song (Live Edit)",
		"Song (Remastered 2011)":            "Song",
		"Song - 2011 Remaster":              "Song",
		"Song (Album Version)":              "Song",
		"Song (feat. Other) (Radio Edit)":   "Song (Radio Edit)",
		"Song":                              "Song",
	} {
		if got := VersionTitle(in); got != want {
			t.Errorf("VersionTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
