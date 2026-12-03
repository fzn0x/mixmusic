package app

import (
	"errors"
	"slices"
	"testing"
)

// TestKeepDownloadsOutOfBackup marks the downloads' folder as out of the
// backup on iPhone and iPad (#905), and nowhere else; a failure leaves the
// downloads be.
func TestKeepDownloadsOutOfBackup(t *testing.T) {
	var marked []string
	var fail error
	was := excludeFromBackup
	excludeFromBackup = func(path string) error {
		marked = append(marked, path)
		return fail
	}
	t.Cleanup(func() { excludeFromBackup = was })
	for _, goos := range []string{"android", "darwin", "windows", "linux"} {
		keepOutOfBackupOn(goos, "/data/downloads")
	}
	if len(marked) != 0 {
		t.Fatalf("marked %q off iOS", marked)
	}
	keepOutOfBackupOn("ios", "/var/mobile/Containers/Data/Application/x/Library/Application Support/MixMusic/downloads")
	if !slices.Equal(marked, []string{"/var/mobile/Containers/Data/Application/x/Library/Application Support/MixMusic/downloads"}) {
		t.Errorf("marked %q on iOS", marked)
	}
	fail = errors.New("the volume doesn't take it")
	keepOutOfBackupOn("ios", "/elsewhere")
	if len(marked) != 2 {
		t.Errorf("marked %q", marked)
	}
}
