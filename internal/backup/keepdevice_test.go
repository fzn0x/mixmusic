package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// stageSettings stages the restore of the settings of a backup in the data
// folder here, which holds settings.json as local says, or a file that
// doesn't read when local is "".
func stageSettings(t *testing.T, here, local string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "b.zip")
	if _, err := Write(path, source(sourceData(t)), Parts); err != nil {
		t.Fatal(err)
	}
	if local == "" {
		local = "{not settings"
	}
	writeFiles(t, here, map[string]string{"settings.json": local})
	b, err := Open(path, Work(here))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Stage(here, Choice{Parts: []Part{Settings}}); err != nil {
		t.Fatal(err)
	}
	b.Close()
}

// appliedSettings applies the restore staged in here, and reads the
// settings it left.
func appliedSettings(t *testing.T, here string) settings.Settings {
	t.Helper()
	if a := Apply(here); a.Err != nil || !a.Restored {
		t.Fatalf("Apply: %+v", a)
	}
	data, err := os.ReadFile(filepath.Join(here, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := settings.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestApplyKeepsTheDeviceAsItIsNow restores the settings of a backup with
// this device's own as they are at the start that applies it, not as they
// were when it was staged: MixMusic runs on meanwhile, and a proxy put
// right then stays (#1290).
func TestApplyKeepsTheDeviceAsItIsNow(t *testing.T) {
	here := t.TempDir()
	staged := settings.Default()
	staged.ProxyAddress, staged.DoH = "socks5://192.168.1.2:1080", settings.DoHGoogle
	stageSettings(t, here, marshal(t, staged))

	now := staged
	now.Proxy, now.ProxyAddress, now.DoH = settings.ProxyNone, "", settings.DoHQuad9
	now.DownloadsFolder = filepath.Join(here, "moved-downloads")
	// Dismissed since the restore was staged: the start keeps it (#1371).
	now.Home.SkippedYTDLPMissing = true
	writeFiles(t, here, map[string]string{"settings.json": marshal(t, now)})

	s := appliedSettings(t, here)
	if s.Theme != "midnight" {
		t.Errorf("the backup's theme didn't come: %q", s.Theme)
	}
	if s.Proxy != now.Proxy || s.ProxyAddress != now.ProxyAddress || s.DoH != now.DoH || s.DownloadsFolder != now.DownloadsFolder {
		t.Errorf("after the start: proxy %q %q, DoH %q, downloads %q; want this device's as they are now", s.Proxy, s.ProxyAddress, s.DoH, s.DownloadsFolder)
	}
	if !s.Home.SkippedYTDLPMissing {
		t.Error("after the start, the offer of a missing yt-dlp dismissed since the staging shows again")
	}
}

// TestApplyReadsTheDeviceUnreadAtStaging restores the settings of a backup
// staged while this device's settings didn't read: once MixMusic saved its
// own, the start takes the device's from them rather than the defaults.
// Settings that still don't read leave what was staged.
func TestApplyReadsTheDeviceUnreadAtStaging(t *testing.T) {
	here := t.TempDir()
	stageSettings(t, here, "")
	now := settings.Default()
	now.Proxy, now.ProxyAddress = settings.ProxyManual, "http://10.0.0.2:3128"
	writeFiles(t, here, map[string]string{"settings.json": marshal(t, now)})
	if s := appliedSettings(t, here); s.Proxy != now.Proxy || s.ProxyAddress != now.ProxyAddress {
		t.Errorf("after the start: proxy %q %q, want this device's %q %q", s.Proxy, s.ProxyAddress, now.Proxy, now.ProxyAddress)
	}

	still := t.TempDir()
	stageSettings(t, still, "")
	if s := appliedSettings(t, still); s.Theme != "midnight" || s.ProxyAddress != settings.Default().ProxyAddress {
		t.Errorf("settings here that never read: theme %q, proxy %q", s.Theme, s.ProxyAddress)
	}
}
