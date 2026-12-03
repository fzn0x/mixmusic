// Package phonefiles is the files of phones and tablets, a native module of
// MixMusic's own: on iPhone and iPad, in swift/, it keeps what MixMusic can
// fetch again, as its downloads, out of iCloud's backup, as Apple asks of
// apps (#905). Other systems have no implementation: NewBackup returns
// errors.ErrUnsupported there.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phonefiles_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phonefiles

// Backup is the system's backup of the app's files.
//
//mygo:native
type Backup interface {
	// Exclude keeps the file or the folder at path, and all the folder
	// holds, out of the backup.
	Exclude(path string) error
}
