package player

// The songs of artists the user blocked (#649): the queue passes over
// their entries as it moves on, whatever "Skip songs you dislike" says, as
// it does over those of the tracks the user disliked, and the entry the
// user chose plays all the same. Blocking an artist marks the entries
// queued already (BlocksChanged), and the one that plays moves on.

import "github.com/fzn0x/mixmusic/locales"

// blockedPassedOver tells why the queue would pass over every entry of
// items, when it passes over some for blocked artists: "" when it passes
// over none for that.
func blockedPassedOver(items []Item) string {
	blocked := 0
	for _, it := range items {
		if it.Skip == SkipBlocked {
			blocked++
		}
	}
	switch {
	case blocked == 0:
		return ""
	case blocked == len(items):
		return locales.PlayerBlockedAll()
	}
	return locales.PlayerBlockedOrSkipped()
}
