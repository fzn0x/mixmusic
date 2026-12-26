//go:build !windows && !linux

package soloist

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
)

// programOf returns the path of the program the process pid runs, as it was
// started: MixMusic starts Soloist by its whole path.
func programOf(pid int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := proc.Command(ctx, "/bin/ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	return strings.TrimSpace(string(out)), err
}
