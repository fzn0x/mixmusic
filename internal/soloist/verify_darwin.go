//go:build darwin

package soloist

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
)

// spotifys is what macOS requires of Soloist: that Apple notarized it, and
// that it is signed with the Developer ID of Spotify's team.
const spotifys = `=notarized and anchor apple generic` +
	` and certificate 1[field.1.2.840.113635.100.6.2.6] exists` +
	` and certificate leaf[field.1.2.840.113635.100.6.1.13] exists` +
	` and certificate leaf[subject.OU] = "2FNC3A47ZF"`

// verify checks that the program at path is signed by Spotify, notarized by
// Apple, and unchanged since: ErrNotSpotifys if not. It is a variable for
// tests.
var verify = func(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := proc.Command(ctx, "/usr/bin/codesign", "--verify", "--strict", "--check-notarization", "-R", spotifys, path).CombinedOutput()
	if err == nil {
		return nil
	}
	// codesign ran, and refused the program.
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.Exited() {
		return fmt.Errorf("%w: %s", ErrNotSpotifys, strings.TrimSpace(string(out)))
	}
	return fmt.Errorf("checking the signature: %w", err)
}
