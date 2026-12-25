//go:build !windows && !darwin

package soloist

import "context"

// verify trusts the program at path: Spotify signs none for Linux, and has no
// checksum of them either. HTTPS to its own address is all there is (client).
// It is a variable for tests.
var verify = func(ctx context.Context, path string) error { return nil }
