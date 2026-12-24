//go:build !windows

package stream

import "runtime"

// lastingFile reports whether the file at path is on storage that stays,
// as lastingPath tells of this system.
func lastingFile(path string) bool { return lastingPath(runtime.GOOS, path) }
