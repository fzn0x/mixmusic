// Package phonemedia is the music of phones that MixMusic reads, a native
// module of MixMusic's own: on Android, in kotlin/, the permission to read
// the songs other apps keep in the phone's shared storage, as its Music
// folder (#902). Android 13 and later call it READ_MEDIA_AUDIO, and 8 to
// 12 READ_EXTERNAL_STORAGE. iOS takes none: MixMusic reads its own folder,
// which the Files app shows.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phonemedia_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phonemedia

import "context"

// Access is the permission to read the songs on the phone.
//
//mygo:native
type Access interface {
	// Granted reports whether the user lets MixMusic read them.
	Granted() bool
	// Ask asks the user to let MixMusic read them, with the system's
	// prompt, and reports whether they do. Android shows no prompt for a
	// permission the user turned down twice: it reports false at once.
	Ask(ctx context.Context) (bool, error)
}

// Edits is the leave to change the songs other apps put in the phone's
// shared storage, which Android lets only those apps change, unless the
// user allows it (#1237). On Android 11 and later the system asks once for
// all the songs of a call, as MediaStore's write request; on Android 10 it
// asks as each song is written.
//
//mygo:native
type Edits interface {
	// Ask has the system ask the user to let MixMusic change the songs
	// at paths, and reports whether they do.
	Ask(ctx context.Context, paths []string) (bool, error)
	// Replace writes the file at from over the song at path, which the
	// user let MixMusic change.
	Replace(ctx context.Context, path string, from string) error
}
