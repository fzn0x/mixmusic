//go:build windows && (amd64 || arm64)

package output

// TakesExclusive reports whether the device of the endpoint id takes a
// stereo stream at rate to itself, in any sample format: false where it
// isn't there. A player that asks for the device to itself at its track's
// rate alone, and converts nothing, plays nothing on one that doesn't, as
// Spotify Soloist (#1635).
func TakesExclusive(id string, rate int) bool {
	return atEndpoint(id, func(dev *iMMDevice) error {
		c, err := dev.activateClient()
		if err != nil {
			return err
		}
		defer c.release()
		for _, f := range formatsFor(0) {
			wf := pcmFormat(2, speakerStereo, f, rate)
			if c.supportsExclusive(&wf) {
				return nil
			}
		}
		return ErrExclusiveFormat
	})
}
