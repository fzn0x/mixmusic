package settings

// Private is the private session (#662), which Settings › Accounts, the
// command palette and the tray turn on and off: while it is on, what it
// covers stays out of the user's history in MixMusic and out of the
// services that keep one. Spotify keeps its own history of what it plays:
// its Web API can't start a private session.
type Private struct {
	// On is set while the session is on. MixMusic ends it as it starts,
	// unless Keep keeps it on.
	On bool `json:"on"`
	// Keep keeps the session on after a restart, until it is turned off:
	// Keep it on after a restart. It is off at first.
	Keep bool `json:"keep"`
	// Plays keeps what plays out of the history and the play log, YouTube
	// Music's history, the scrobbling services and the music server, and
	// clears the Discord status, while the session is on. It is on at
	// first.
	Plays bool `json:"plays"`
	// Searches keeps the searches out of the recent searches and the songs
	// named out of Identified, and searches YouTube Music signed out,
	// while the session is on. It is on at first.
	Searches bool `json:"searches"`
}

// defaultPrivate is the private session of a new install: off, covering
// the plays and the searches once it's on.
func defaultPrivate() Private { return Private{Plays: true, Searches: true} }

// CoversPlays reports whether a private session is on that keeps the plays
// private.
func (p Private) CoversPlays() bool { return p.On && p.Plays }

// CoversSearches reports whether a private session is on that keeps the
// searches private.
func (p Private) CoversSearches() bool { return p.On && p.Searches }
