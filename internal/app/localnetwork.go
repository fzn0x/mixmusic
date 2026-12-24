package app

// The music folders on a network drive (#925), which the system can't
// watch for changes, as another computer makes them: they're scanned
// again on a timer, as Settings › Playback › Music on this computer has
// it, every 15 minutes at first, while the network is there. The scan
// reads only what changed in them, and passes over the other folders.

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// rescanMinute is how long a minute of the setting lasts: tests shorten
// it.
var rescanMinute = time.Minute

// networkRescanEvery is how often the settings s have the folders on a
// network drive scanned again: never when it's 0.
func networkRescanEvery(s settings.Settings) time.Duration {
	return time.Duration(max(s.NetworkRescan, 0)) * rescanMinute
}

// followNetworkRescan has the folders on a network drive scanned as the
// settings s say, once their watch began.
func (a *App) followNetworkRescan(s settings.Settings) {
	a.localScans.mu.Lock()
	w := a.localScans.watch
	a.localScans.mu.Unlock()
	if w != nil {
		w.Every(networkRescanEvery(s))
	}
}

// scanNetworkFolders scans again the folders of music of some, those on a
// network drive, beside the caller: the others, of the folders scanned
// last, stay as the last scan found them.
func (a *App) scanNetworkFolders(some []string) {
	sc := &a.localScans
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.ctx.Err() != nil {
		return
	}
	sc.wg.Add(1)
	go func() {
		defer sc.wg.Done()
		a.scanFolders(func(folders []string) {
			if err := a.localFiles.ScanSome(sc.ctx, folders, some); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("mixmusic: scanning the music folders on a network drive: %v", err)
			}
		})
	}()
}

// OnNetworkDrive reports whether a folder of music can't be watched for
// changes as it's on a network drive, so that it's scanned again on a
// timer: false before MixMusic watches the folders.
func (l *LocalFiles) OnNetworkDrive(folder string) bool {
	l.a.localScans.mu.Lock()
	w := l.a.localScans.watch
	l.a.localScans.mu.Unlock()
	return w != nil && w.OnNetwork(folder)
}
