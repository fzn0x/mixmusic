//go:build darwin && !ios && (amd64 || arm64)

package output

// What this computer plays, on macOS from 14.2 on: a global tap, which
// hears every process, made as the visualizer's process tap is
// (tap_darwin.go), under the same permission to record what other apps
// play, as song recognition hears it (#637).

import "github.com/ebitengine/purego/objc"

// CaptureSystem starts hearing what every process plays, through a global
// tap, as interleaved float32 stereo at Rate, which the capture's
// goroutine hands to write about every 10 ms; write must not block. While
// nothing plays, write is given silence at the same pace. It returns once
// the capture runs, or why it can't: ErrNoLoopback before macOS 14.2, and
// ErrRefused once the user refused MixMusic to record what other apps
// play. The first capture has macOS ask them, and waits for their answer.
func CaptureSystem(write func([]float32)) (Hearing, error) {
	if err := loadTaps(); err != nil {
		return nil, err
	}
	if !ask() {
		return nil, ErrRefused
	}
	t, err := startTap(func() objc.ID {
		// Of no process left out: every one.
		none := class("NSArray").Send(sel("array"))
		return class("CATapDescription").Send(sel("alloc")).Send(sel("initStereoGlobalTapButExcludeProcesses:"), none)
	}, tapUnmuted, "MixMusic's song recognition")
	if err != nil {
		return nil, err
	}
	return runTap(t, write), nil
}
