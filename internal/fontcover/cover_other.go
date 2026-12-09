//go:build !linux || android || !(amd64 || arm64)

package fontcover

// Windows and macOS draw these scripts with fonts of their own, and the
// phones' systems too: nothing is asked there.
const supported = false

func systemCovers(Script) (covered, known bool) { return true, false }
