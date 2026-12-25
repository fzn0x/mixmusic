//go:build linux && !android && (amd64 || arm64)

package portal

import "fmt"

func nameApp(id string) error {
	if err := loadGIO(); err != nil {
		return err
	}
	// The first application made is GLib's default one from then on, and is
	// kept for good. It is never registered: it takes no name on the bus.
	if gApplicationNew(id, 0) == 0 {
		return fmt.Errorf("portal: GLib takes no application of the ID %q", id)
	}
	return nil
}
