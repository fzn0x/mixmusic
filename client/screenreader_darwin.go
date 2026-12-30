//go:build darwin && !ios

package main

import "github.com/ebitengine/purego/objc"

// systemReaderRuns asks macOS whether VoiceOver runs. Main thread.
func systemReaderRuns() (on bool) {
	withPool(func() {
		if all := class("NSWorkspace").Send(sel("sharedWorkspace")); all != 0 {
			on = objc.Send[bool](all, sel("isVoiceOverEnabled"))
		}
	})
	return on
}
