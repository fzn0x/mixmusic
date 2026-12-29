package scrobble

import "errors"

// ErrKeyRefused is the error of a call with a key whose plays the service
// doesn't take: the session or the token the user gave is no longer good, or
// its account may send none for now. A service's own error tells it through
// errors.Is. The plays wait until SetSession gives another key, or the same
// one again once the account is sorted out.
var ErrKeyRefused = errors.New("scrobble: the service refused the key")

// IsRejected reports whether err tells that the service refused the plays
// sent for what they hold, as the Rejected method of an error of err's
// chain says: such plays are not sent again. Any other error but
// ErrKeyRefused keeps them for later.
func IsRejected(err error) bool {
	var r interface{ Rejected() bool }
	return errors.As(err, &r) && r.Rejected()
}
