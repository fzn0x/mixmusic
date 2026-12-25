package soloist

import (
	"errors"
	"io/fs"

	"golang.org/x/sys/windows"
)

// busy tells whether err is of a file another program holds for a moment, as an
// antivirus does one just written, or the system one of a program that just
// ended.
func busy(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_DIR_NOT_EMPTY)
}
