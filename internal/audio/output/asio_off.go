//go:build !windows || !(amd64 || arm64) || noasio

package output

// listASIO lists no ASIO drivers: this build plays on none (asio.go).
var listASIO = func() ([]ASIODriver, error) { return nil, nil }

// showASIOPanel shows no driver's settings: this build plays through none.
func showASIOPanel(string) (<-chan struct{}, error) { return nil, ErrASIOUnavailable }
