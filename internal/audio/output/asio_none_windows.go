//go:build windows && (amd64 || arm64) && noasio

package output

// playASIO plays on no ASIO driver, as this build plays on none, built
// with -tags noasio: the stream plays on the default device, and says why.
func (s *Stream) playASIO(ready chan<- error) (chan<- error, bool, error) {
	s.why = ErrASIOUnavailable
	return ready, false, nil
}
