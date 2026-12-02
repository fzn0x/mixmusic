//go:build (!windows && !linux && !(darwin && (amd64 || arm64))) || ios

package localfiles

// watchFolder watches nothing here: MixMusic reads the folders as it
// starts, and when asked.
func watchFolder(string, Changes) (func(), error) { return nil, ErrCantWatch }
