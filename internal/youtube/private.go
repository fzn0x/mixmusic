package youtube

// A private session (#662): what it keeps from the account, which the
// client checks itself, just before it sends, so that a report that waited
// in the background while the session started goes nowhere.

import "errors"

// Private is what a private session keeps from the account: its plays, its
// searches, or both.
type Private struct {
	// Plays keeps the plays from the account's history: ReportPlay sends
	// nothing, StartWatch fails with ErrPrivate, and a Watch's reports go
	// nowhere, each as it is about to send.
	Plays bool
	// Searches asks Search, and so SearchAll and SearchPodcasts, and
	// Suggestions as a visitor YouTube doesn't know, through the anonymous
	// call: signed out, without the visitor ID, so that the account's
	// search history keeps none of them, and the answers hold nothing made
	// for the account.
	Searches bool
}

// ErrPrivate is what StartWatch fails with while a private session keeps
// the plays from the account's history.
var ErrPrivate = errors.New("youtube music: a private session keeps the play from the history")

// SetPrivate keeps what p says from the account, from the next request on,
// until it is set again.
func (c *Client) SetPrivate(p Private) {
	c.mu.Lock()
	c.private = p
	c.mu.Unlock()
}

// privacy is what a private session keeps from the account now.
func (c *Client) privacy() Private {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.private
}

// searchOptions are how a search asks: signed out while a private session
// keeps the searches.
func (c *Client) searchOptions() callOptions {
	return callOptions{anonymous: c.privacy().Searches}
}
