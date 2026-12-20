// Package phonefiles is the files of phones and tablets, a native module of
// MixMusic's own: on iPhone and iPad, in swift/, it keeps what MixMusic can
// fetch again, as its downloads, out of iCloud's backup, as Apple asks of
// apps (#905); on Android, in kotlin/, it finds the SD cards and the USB
// drives where the downloads may go instead of the phone's own storage,
// and tells as they go and come back (#1440). Each constructor returns
// errors.ErrUnsupported where the system has no such thing: NewBackup on
// Android, NewStorage on iOS, and both on computers.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phonefiles_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phonefiles

import "io"

// Backup is the system's backup of the app's files.
//
//mygo:native
type Backup interface {
	// Exclude keeps the file or the folder at path, and all the folder
	// holds, out of the backup.
	Exclude(path string) error
}

// Storage is the removable storage of an Android phone or tablet: its SD
// card, or a USB drive, where the app keeps files in a folder of its own,
// which needs no permission and the app's removal deletes, as
// Context.getExternalFilesDirs gives it. Android 11 and later keep other
// apps out of it; on 8 to 10 an app allowed to read the shared storage
// reads it too.
//
//mygo:native
type Storage interface {
	// Volumes returns the removable volumes mounted now, which the app
	// can write to: not the phone's own storage, nor a card formatted as
	// part of it, which the system counts as the phone's.
	Volumes() ([]Volume, error)
	// Free returns how many bytes the app may still write on the volume
	// that holds path, or its nearest folder that is there.
	Free(path string) (int64, error)
	// OnChange calls changed as a volume is mounted, ejected, unmounted or
	// taken out, with its root, as "/storage/1234-ABCD", and whether it
	// is mounted now, until the subscription is closed. An eject comes
	// before the unmount: the system ends an app that still holds files
	// open there once it unmounts it.
	OnChange(changed func(root string, mounted bool)) io.Closer
}

// Volume is a removable volume mounted.
type Volume struct {
	// ID is the volume's UUID, as "1234-ABCD": "" when it has none.
	ID string
	// Name is what the system calls it, in the user's language, as
	// "SanDisk SD card" or "USB drive".
	Name string
	// Folder is the app's own folder on it, as
	// "/storage/1234-ABCD/Android/data/<package>/files".
	Folder string
	// Free is how many bytes the app may still write there, and Size how
	// many the volume holds.
	Free int64
	Size int64
}
