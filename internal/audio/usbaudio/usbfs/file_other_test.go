//go:build !(linux && (amd64 || arm64 || arm))

package usbfs

import (
	"errors"
	"testing"
)

func TestOpenUnsupported(t *testing.T) {
	if _, err := Open(3, small); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Open: %v; want ErrUnsupported", err)
	}
}
