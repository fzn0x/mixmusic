package backup

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestKeepLocalYTDLPNotice restores settings whose dismissal of Home's
// offer of a missing yt-dlp differs from this computer's (#1371): this
// computer's stays, both ways, as its yt-dlp path does, while the release
// of yt-dlp the user put off comes with the backup, as before.
func TestKeepLocalYTDLPNotice(t *testing.T) {
	for _, dismissedHere := range []bool{false, true} {
		there, here := settings.Default(), settings.Default()
		there.Home.SkippedYTDLPMissing, here.Home.SkippedYTDLPMissing = !dismissedHere, dismissedHere
		there.YTDLPPath, here.YTDLPPath = "/there/yt-dlp", "/here/yt-dlp"
		there.Home.SkippedYTDLP = "2026.12.01"
		got := KeepLocal(there, here)
		if got.Home.SkippedYTDLPMissing != dismissedHere {
			t.Errorf("dismissed here %v, in the backup %v: restored %v", dismissedHere, !dismissedHere, got.Home.SkippedYTDLPMissing)
		}
		if got.YTDLPPath != "/here/yt-dlp" {
			t.Errorf("yt-dlp's path restored as %q", got.YTDLPPath)
		}
		if got.Home.SkippedYTDLP != "2026.12.01" {
			t.Errorf("the release put off restored as %q", got.Home.SkippedYTDLP)
		}
	}
}
