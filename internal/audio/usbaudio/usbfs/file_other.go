//go:build !(linux && (amd64 || arm64 || arm))

package usbfs

import (
	"errors"
	"fmt"
	"runtime"
)

// Open returns an error wrapping errors.ErrUnsupported: usbfs is Linux's,
// and its ioctls are laid out here for arm64, 32-bit arm and amd64 alone.
func Open(fd int, c Config) (*Device, error) {
	return nil, fmt.Errorf("usbfs: %w on %s/%s", errors.ErrUnsupported, runtime.GOOS, runtime.GOARCH)
}
