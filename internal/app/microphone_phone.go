//go:build ios || android

package app

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/audio/output"
)

// Phones have no song recognition, nor its microphone: permissionflow,
// whose native code would come into a phone's build, stays out of it.

const microphonePage = false

func askMicrophone(context.Context) error { return output.ErrNoMicrophone }

func openMicrophoneSettings() error { return errors.ErrUnsupported }
