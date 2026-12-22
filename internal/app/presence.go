package app

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// presenceSkew is how far the position may drift from what Discord was
// told before MixMusic tells it again, as after a seek.
const presenceSkew = 3 * time.Second

// presence shows what plays on the user's Discord profile.
type presence struct {
	mu      sync.Mutex
	client  presenceClient
	appID   string
	trackID string
	playing bool
	start   time.Time // when the track would have started, at its position
	speed   float64
	look    presenceLook
	warned  bool
	busy    bool
	// pending is the newest report that came while a call was in flight,
	// which the call makes once it returns: the player may send no other,
	// as while paused.
	pending *presenceReport
	// last is the newest report, which woke tells again.
	last *presenceReport
	// unsure is set while what Discord shows isn't known, as after a call
	// failed, which may have left the status before it up, or as MixMusic
	// came back to the foreground: the next report goes, whatever it is.
	unsure bool
	// tv is set in the TV build, which tells Discord nothing: there's no
	// Discord app for TVs (#1151).
	tv bool

	// artistOf and qualityOf find what the status shows that the player's
	// report doesn't tell (discordextras.go): the artist's picture, which
	// asks the service, and the format and bitrate. The App sets them;
	// without them the status shows neither.
	artistOf  func(ctx context.Context, t media.Track) (string, error)
	qualityOf func(t media.Track) string
	// artists keeps the pictures found by the artist's ID, "" for an
	// artist without one, and fetching the IDs being asked.
	artists  map[string]string
	fetching map[string]bool
	asked    map[string]time.Time
	// quality is what qualityOf told of the track qualityFor, when it
	// asked, which it does again, while it knows nothing, every
	// qualityRetry.
	quality    string
	qualityFor string
	qualityAt  time.Time
}

// qualityRetry is how long presence waits to ask for the quality of a
// track again while it isn't known: Track info reads the file of the
// track, which is not for every report.
const qualityRetry = 5 * time.Second

// artistRetry is how long presence waits to ask for an artist's picture
// again after the service failed to tell it.
const artistRetry = time.Minute

// presenceClient is what presence tells Discord through: a
// discord.Client.
type presenceClient interface {
	SetActivity(ctx context.Context, a discord.Activity) error
	Clear(ctx context.Context) error
	Close() error
}

// newPresenceClient connects to Discord as the app appID: over the Discord
// app's IPC on a computer, and through discordphone's module on a phone or
// a tablet (discordphone.go).
var newPresenceClient = func(appID string) presenceClient {
	if onPhone {
		return newPhonePresence(appID)
	}
	return discord.New(appID)
}

// update tells Discord what plays now, as d chooses, when it changed:
// another track, play or pause, a seek, or what d chooses. A paused or
// stopped player clears the presence, unless d keeps a paused track; a
// track that loads plays (NowPlaying.plays), so that the presence goes
// from one track to the next without clearing between them.
func (p *presence) update(d settings.Desktop, np NowPlaying) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.updateLocked(d, np)
}

// presenceApp is the Discord application the status shows as: d's, or on
// an iPhone or an iPad the build's own, which the user's account is linked
// to (#1151).
func presenceApp(d settings.Desktop) string {
	if id := phoneBuildApp(); id != "" {
		return id
	}
	return d.DiscordApp()
}

// presenceReport is a report that came while a call was in flight.
type presenceReport struct {
	d  settings.Desktop
	np NowPlaying
	at time.Time
}

// now is the report as the player would make it now: a track that plays
// has moved on since.
func (r presenceReport) now() NowPlaying {
	np := r.np
	if np.Playing && !np.Loading {
		np.PositionMs += int(float64(time.Since(r.at).Milliseconds()) * np.speed())
	}
	return np
}

// updateLocked is update, with p.mu held.
func (p *presence) updateLocked(d settings.Desktop, np NowPlaying) {
	// The newest report wins over one that waits for the call in flight.
	p.pending = nil
	p.last = &presenceReport{d: d, np: np, at: time.Now()}
	appID := presenceApp(d)
	// A phone without discordphone's module, and a TV, tell Discord
	// nothing (#1151).
	if !d.DiscordPresence || appID == "" || (onPhone && (p.tv || !PhoneDiscord())) {
		if p.client != nil {
			p.client.Close() // Discord clears the presence of a closed connection
			p.client, p.trackID, p.playing, p.unsure = nil, "", false, false
		}
		return
	}
	if p.client == nil || p.appID != appID {
		if p.client != nil {
			p.client.Close()
		}
		p.client, p.appID, p.trackID, p.playing, p.warned, p.unsure = newPresenceClient(appID), appID, "", false, false, false
	}
	now := time.Now()
	x := p.extras(d, np, now)
	playing, speed, start, look := np.plays(), np.speed(), presenceStart(np, now), presenceLookOf(d, x)
	trackID := ""
	if np.Track != nil {
		trackID = np.Track.ID
	}
	drift := start.Sub(p.start)
	if !p.unsure && trackID == p.trackID && playing == p.playing && look == p.look &&
		(!playing || (speed == p.speed && drift < presenceSkew && drift > -presenceSkew)) {
		return
	}
	if p.busy {
		p.pending = &presenceReport{d: d, np: np, at: now}
		return
	}
	p.trackID, p.playing, p.start, p.speed, p.look, p.busy, p.unsure = trackID, playing, start, speed, look, true, false
	client := p.client
	activity := DiscordActivityWith(d, np, now, x)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var err error
		if activity != nil {
			err = client.SetActivity(ctx, *activity)
		} else {
			err = client.Clear(ctx)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.busy = false
		// A report that came meanwhile goes now, after what failed is
		// marked to go again.
		defer func() {
			if r := p.pending; r != nil {
				p.updateLocked(r.d, r.now())
			}
		}()
		if err != nil {
			// Try again with the next report, whatever it is: a status
			// that failed may have left the one before it up, which even
			// a report of nothing playing clears.
			p.trackID, p.playing, p.unsure = "", false, true
			if !errors.Is(err, discord.ErrNotRunning) && !p.warned {
				p.warned = true
				log.Printf("mixmusic: Discord presence: %v", err)
			}
		} else {
			p.warned = false
		}
	}()
}

// woke tells Discord what plays again, as MixMusic comes back to the
// foreground: a phone's client calls its module, which it left alone a
// while after the Discord app was missing or MixMusic showed no window
// (#1151). The status may have gone with MixMusic's window, which the
// module reaches the Discord app through, and the player sends no report
// while paused: so the newest report goes again at once, whatever was
// shown, beside the caller, MyGo's main thread (phoneWokeRun), read as it
// goes, so that a report that came meanwhile wins.
func (p *presence) woke() {
	p.mu.Lock()
	c, ok := p.client.(*phonePresence)
	if ok {
		c.woke()
	}
	p.mu.Unlock()
	if !ok {
		return
	}
	phoneWokeRun(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.client != c {
			return // closed or replaced meanwhile, by a report that went
		}
		if r := p.last; r != nil {
			p.unsure = true
			p.updateLocked(r.d, r.now())
		}
	})
}

// phoneWokeRun runs woke's resend beside the caller. Tests set it.
var phoneWokeRun = func(f func()) { go f() }

// presenceLook is what Settings › Desktop chooses that the presence shows,
// and what it found of the track that the report doesn't tell, which, once
// it changes, shows what plays again.
type presenceLook struct {
	activity, member, name, first, second string
	large, small, largeURL, smallURL      string
	largeText, smallText                  string
	buttons                               [2]settings.DiscordButton
	timeLeft, listen, button2, keptPaused bool
	cover, badge                          bool
	extras                                DiscordExtras
}

// presenceLookOf is what d chooses that the presence shows, with x.
func presenceLookOf(d settings.Desktop, x DiscordExtras) presenceLook {
	return presenceLook{
		activity: d.DiscordActivity, member: d.DiscordMemberLine,
		name: d.DiscordName, first: d.DiscordFirstLine, second: d.DiscordSecondLine,
		large: d.DiscordLarge(), small: d.DiscordSmall(), largeURL: d.DiscordLargeURL, smallURL: d.DiscordSmallURL,
		largeText: d.DiscordLargeText, smallText: d.DiscordSmallText, buttons: d.DiscordButtons,
		timeLeft: d.DiscordTimeLeft, listen: d.DiscordListenButton, button2: d.DiscordButton2, keptPaused: d.DiscordKeepWhilePaused,
		extras: x,
	}
}

// extras finds what d's status shows of np's track that the report doesn't
// tell, when it shows it: p.mu is held. The artist's picture comes from the
// service, asked once for each artist beside the update, which shows what
// plays again once it is found.
func (p *presence) extras(d settings.Desktop, np NowPlaying, now time.Time) DiscordExtras {
	var x DiscordExtras
	t := np.Track
	if t == nil {
		return x
	}
	if p.qualityOf != nil && discordUses(d, "quality") {
		if p.qualityFor != t.ID || (p.quality == "" && now.Sub(p.qualityAt) >= qualityRetry) {
			p.qualityFor, p.quality, p.qualityAt = t.ID, p.qualityOf(*t), now
		}
		x.Quality = p.quality
	}
	if p.artistOf != nil && discordWantsArtist(d) && len(t.Artists) > 0 && t.Artists[0].ID != "" {
		id := t.Artists[0].ID
		if image, ok := p.artists[id]; ok {
			x.ArtistImage = image
		} else if !p.fetching[id] && now.Sub(p.asked[id]) >= artistRetry {
			if p.fetching == nil {
				p.fetching, p.asked = map[string]bool{}, map[string]time.Time{}
			}
			p.fetching[id], p.asked[id] = true, now
			go p.findArtist(id, *t)
		}
	}
	return x
}

// findArtist asks for the picture of the artist id of t, and keeps it, for
// the next report to show.
func (p *presence) findArtist(id string, t media.Track) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	image, err := p.artistOf(ctx, t)
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.fetching, id)
	if err != nil {
		return // the next report asks again
	}
	if p.artists == nil {
		p.artists = map[string]string{}
	}
	p.artists[id] = image // the next report shows what plays again, with it
}

// largeArtwork picks the artwork Discord and the system's media controls
// show: an https image of about 512 pixels.
func largeArtwork(images []media.Image) string {
	best := ""
	bestWidth := 0
	for _, img := range images {
		if !strings.HasPrefix(img.URL, "https://") {
			continue
		}
		if best == "" || (bestWidth < 512 && img.Width > bestWidth) || (img.Width >= 512 && img.Width < bestWidth) {
			best, bestWidth = img.URL, img.Width
		}
	}
	return best
}
