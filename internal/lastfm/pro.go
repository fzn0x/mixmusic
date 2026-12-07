package lastfm

import "errors"

// codeProRequired is Last.fm's answer, with HTTP 403, since 1 December
// 2026, to a method of an API key whose account has no Last.fm Pro: "Pro
// Required - The owner of this API key must have an active Pro
// subscription to call this method". Without Pro, only track.scrobble,
// track.updateNowPlaying, track.removeNowPlaying and auth's methods work:
// track.love and track.unlove don't.
const codeProRequired = 33

// ProRequired reports whether err is Last.fm's refusal of a method for
// want of Last.fm Pro on the API key's account.
func ProRequired(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == codeProRequired
}
