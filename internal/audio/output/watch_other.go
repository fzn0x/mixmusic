//go:build !((ios || android) && (amd64 || arm64 || arm))

package output

// WatchDevices tells nothing on computers, whose streams look for their
// devices themselves, and whose windows look for them again as the user
// asks: it returns how to stop.
func WatchDevices(changed func()) (stop func()) { return func() {} }
