package app

// The downloads out of iCloud's backup (#905): iPhone and iPad back an
// app's files up, but for what the app marks as such, as Apple asks of
// what it can fetch again. MixMusic fetches its downloads again, and a
// backup of them would take the user's iCloud space.

import (
	"log"
	"runtime"

	"github.com/fzn0x/mixmusic/internal/phonefiles"
)

// excludeFromBackup keeps path out of the system's backup, through the
// native module phonefiles; tests set it.
var excludeFromBackup = func(path string) error {
	b, err := phonefiles.NewBackup()
	if err != nil {
		return err
	}
	return b.Exclude(path)
}

// keepOutOfBackup keeps the downloads' folder out of iCloud's backup on
// iPhone and iPad, once MyGo is ready to call the module.
func keepOutOfBackup(folder string) {
	if runtime.GOOS != "ios" {
		return
	}
	whenReady(func() { go keepOutOfBackupOn("ios", folder) })
}

// keepOutOfBackupOn keeps folder out of the backup on goos, where it backs
// an app's files up: iOS's. A failure is logged, and the downloads go on.
func keepOutOfBackupOn(goos, folder string) {
	if goos != "ios" {
		return
	}
	if err := excludeFromBackup(folder); err != nil {
		log.Printf("mixmusic: keeping the downloads out of iCloud's backup: %v", err)
	}
}
