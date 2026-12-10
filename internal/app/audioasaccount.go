package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// audioAsAccountSession returns the cookies of the user's YouTube Music
// session for the resolver to ask for streams as, while "Play audio as
// your account" is on (stream.Resolver.SetAsAccount): nil signed out,
// once YouTube ended the session, and while MixMusic uses another Google
// account of the session than its first. yt-dlp can be told a brand
// channel of an account (audioAsAccountDataSyncID), but not which Google
// account of the session to ask as: it asks as the first one, as YouTube
// serves the watch page it reads to the first account of a session
// (yt-dlp 2026.10.26 and 2026.11.23, yt_dlp/extractor/youtube/_base.py,
// _extract_session_index), which may not be the account the user chose,
// nor one that has Premium.
func (a *App) audioAsAccountSession() []*http.Cookie {
	if a.noAudioAsAccountSession() != "" {
		return nil
	}
	return a.youtube.Cookies()
}

// noAudioAsAccountSession tells why audioAsAccountSession gives no
// session, for the words of a track YouTube plays only to some signed-in
// viewers (stream.Resolver.NoSession): "" while it gives one.
func (a *App) noAudioAsAccountSession() string {
	switch {
	case !a.youtube.SignedIn():
		return stream.AccountSignedOut
	case a.youtube.Rejected():
		return stream.AccountEnded
	case a.youtube.AuthUser() != 0:
		return stream.AccountNotFirst
	}
	return ""
}

// audioChannel keeps the data sync ID of the brand channel the resolver
// asks as, as the account list tells it, for the page ID it was read for:
// it holds for as long as the channel does.
type audioChannel struct {
	mu     sync.Mutex
	pageID string
	id     string
}

// audioAsAccountDataSyncID tells yt-dlp which identity of the session to
// ask as (stream.Resolver.DataSyncID): the data sync ID of the brand
// channel chosen under Settings › Accounts › Account and channel, which
// its data_sync_id argument takes, as "channel||account", or "" for the
// account itself. The account list tells it, which is asked once for a
// channel; when it can't be read, or doesn't tell it, the error has the
// stream found signed out.
func (a *App) audioAsAccountDataSyncID(ctx context.Context) (string, error) {
	pageID := a.youtube.Channel()
	if pageID == "" {
		return "", nil
	}
	user := a.youtube.AuthUser()
	c := &a.audioChannel
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pageID == pageID && c.id != "" {
		return c.id, nil
	}
	channels, err := a.youtube.Channels(ctx)
	if err != nil {
		return "", fmt.Errorf("reading the account list: %w", err)
	}
	for _, ch := range channels {
		if ch.PageID == pageID && ch.AuthUser == user && ch.DataSyncID != "" {
			if !strings.HasPrefix(ch.DataSyncID, pageID+"||") {
				break
			}
			c.pageID, c.id = pageID, ch.DataSyncID
			return c.id, nil
		}
	}
	return "", errors.New("the account list tells no data sync ID for it")
}

// AsAccountOnce has the next play of a track ask for its audio as the
// user's YouTube Music account, once: of a YouTube Music track, or of the
// recording found of a Spotify track. The toast of a track YouTube asks
// to sign in to play offers it while Play audio as your account is off
// (stream.OffersAccount, #644).
func (p *Player) AsAccountOnce(track media.Track) {
	yt, ok := p.a.matcher.Matched(track)
	if !ok {
		return
	}
	if _, videoID, err := media.ParseID(yt.ID); err == nil {
		p.a.resolver.AsAccountOnce(videoID)
	}
}
