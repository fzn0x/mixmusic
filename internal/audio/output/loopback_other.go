//go:build (!(windows && (amd64 || arm64)) && !(darwin && (amd64 || arm64))) || ios

package output

// Capture hears what a process plays: only on Windows and macOS.
type Capture struct{}

// CaptureProcess returns ErrNoLoopback: only Windows and macOS hear what a
// process plays.
func CaptureProcess(pid uint32, write func([]float32)) (*Capture, error) {
	return nil, ErrNoLoopback
}

// Stop does nothing.
func (c *Capture) Stop() {}

// Err returns nil.
func (c *Capture) Err() error { return nil }
