//go:build !windows

package soloist

import (
	"errors"
	"syscall"
)

// busy tells whether err is of a program that can't start yet: one just written
// is open still in another that MixMusic starts at the same moment.
func busy(err error) bool { return errors.Is(err, syscall.ETXTBSY) }
