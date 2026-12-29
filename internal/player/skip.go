package player

// Passing over entries as the queue moves on by itself: at the end of a
// track, on Next and Previous, round the queue on repeat all, into a radio
// autoplay adds, and from the start of a list played. An entry is passed
// over for a reason (Item.Skip): the user disliked its track, or YouTube
// labels it as made with AI, as the settings skip those, or its artist is
// one the user blocked, whatever the settings say (#649). An entry the user
// chose (Item.Chosen) plays all the same.
//
// The reasons the player knows as an entry is made, or later, it keeps in
// Item.Skip. The label of AI the app may have to ask YouTube for: a move
// checks such an entry before it plays it (labels.go).

import (
	"errors"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// maxEmptyRadios stops autoplay once that many radios in a row added
// nothing that played.
const maxEmptyRadios = 3

// passState is what the player keeps of passing over entries, on its
// goroutine.
type passState struct {
	// gate is the check of the entry a move reached, which the move waits
	// for.
	gate *labelGate
	// skipped holds the entries passed over since a track last played,
	// told in one notice once one plays.
	skipped []skippedEntry
	// ahead counts the checks of the entries after aheadOf, the current
	// entry, as it plays.
	aheadOf string
	ahead   int
	// lastPlayed is the track that last played, which a radio starts from
	// when no entry is current.
	lastPlayed *media.Track
	// radios counts the radios added since a track last played.
	radios int
	// toldPaused is set once the user was told that the checks of labels
	// pause, until a check answers again.
	toldPaused bool
	// movedTo is the load token of the entry the player last moved to by
	// itself, rather than the user chose, and movedBack is set when it moved
	// back to it.
	movedTo   int
	movedBack bool
}

// skippedEntry is an entry passed over, and why.
type skippedEntry struct {
	uid, title, why string
	// spotify is set for a Spotify track, of which YouTube labels the
	// recording on YouTube Music.
	spotify bool
}

// move is the player moving on by itself, forward or back, past the
// entries the queue passes over.
type move struct {
	dir int
	// ended is set when the current track ended, rather than the user
	// skipping it.
	ended bool
	// paused is set for a move that holds the entry it reaches paused, as
	// leaving a track the user disliked while it was paused.
	paused bool
	// leaving is set for a move from a current entry the queue now passes
	// over, which stops once there's nothing else.
	leaving bool
	// from is the UID of the entry current as the move began, or "".
	from string
	// wrapped is set once the move went round the queue, on repeat all.
	wrapped bool
	// held is set once the move stopped what played.
	held bool
	// passed counts the entries the move passed over, ai those of them
	// YouTube labels as made with AI, and blocked those by an artist the
	// user blocked.
	passed, ai, blocked int
}

// moveOn starts a move forward from the current entry, at the index it
// returns, or from the entry a move waits for the check of: Next, pressed
// meanwhile, moves on from that one.
func (p *Player) moveOn(ended bool) (*move, int) {
	m := &move{dir: 1, ended: ended}
	at := p.s.Index
	if cur, ok := p.s.Current(); ok {
		m.from = cur.UID
	}
	if g := p.passing.gate; g != nil && g.token == p.loadToken {
		if i := p.indexOf(g.uid); i >= 0 {
			at = i
		}
		m.from, m.held, m.wrapped, m.leaving = g.m.from, true, g.m.wrapped, g.m.leaving
	}
	return m, at
}

// moveBack starts a move back from the current entry.
func (p *Player) moveBack() *move {
	m := &move{dir: -1}
	if cur, ok := p.s.Current(); ok {
		m.from = cur.UID
	}
	return m
}

// skipOf tells why the queue passes over a new entry of t: the user
// disliked it, it is a music video, or the app knows YouTube labels it as
// made with AI, as the settings skip those; "" for one that plays, or that
// waits for its check.
func (p *Player) skipOf(t media.Track) string {
	if p.hides(t) {
		return SkipExplicit
	}
	if why := p.svc.Skip(t); why != "" {
		return why
	}
	return p.undislikedSkip(t)
}

// step goes on with the move m from the entry at i: it plays the first
// entry from there, in m's direction, that the queue doesn't pass over,
// and once there is none, goes round, adds a radio or stops.
func (p *Player) step(m *move, i int) {
	q := p.s.Queue
	for ; i >= 0 && i < len(q); i += m.dir {
		if q[i].Skip == "" {
			p.goTo(m, i)
			return
		}
		p.passOver(m, q[i], q[i].Skip)
	}
	if m.dir < 0 {
		switch {
		case p.s.Repeat == RepeatAll && !m.wrapped && len(q) > 1:
			m.wrapped = true
			p.step(m, len(q)-1)
		case m.held:
			// Nothing before it plays: the current track, which the move
			// stopped, starts over.
			p.playAt(p.s.Index, 0, true)
		default:
			p.seek(0)
			p.tellSkipped()
		}
		return
	}
	p.pastEnd(m)
}

// pastEnd goes on with the move m past the end of the queue: round to its
// start on repeat all, to a radio of the last entry it doesn't pass over,
// with autoplay, or it stops there.
func (p *Player) pastEnd(m *move) {
	if p.s.Repeat == RepeatAll && !m.wrapped {
		m.wrapped = true
		p.step(m, 0)
		return
	}
	if m.leaving && !m.held {
		// The track the queue now passes over stops.
		p.halt()
		m.held = true
	}
	switch {
	case p.s.Repeat == RepeatAll:
		// Round the whole queue, nothing played.
		p.stopMove(m, locales.PlayerRestPassedOver(m.what()))
		return
	case !p.svc.Settings().Autoplay || m.ended && m.paused:
		p.stopMove(m, locales.PlayerRestPassedOver(m.what()))
		return
	case p.passing.radios >= maxEmptyRadios:
		p.stopMove(m, locales.PlayerAutoplayRadios(m.what()))
		return
	}
	seed, ok := p.radioSeed()
	if !ok && p.s.Index < 0 && p.passing.lastPlayed != nil && p.skipOf(*p.passing.lastPlayed) == "" {
		// What played last, before a list whose tracks were all passed
		// over, and none became current.
		seed, ok = Item{Track: *p.passing.lastPlayed}, true
	}
	// A podcast's episode has no radio: YouTube Music's of one is of songs
	// unlike it. The show's next episode the user hasn't heard follows it
	// instead (#589). A track of the user's own, on this computer or their
	// music server, has no radio: autoplay goes on from their own songs
	// where the app gives them (taste.go), else it stops.
	if !ok || !p.radioFor(seed.Track) {
		p.stopMove(m, "")
		return
	}
	if spoken(seed.Track) {
		p.playNextEpisode(seed, m)
		return
	}
	token := p.loadToken
	then := func(added bool, err error) {
		switch {
		case token != p.loadToken:
		case added:
			p.step(m, p.s.Index+1)
		case m.ended && p.radioOffline(err):
			p.waitRadio()
		case errors.Is(err, errOnlyLabeled):
			m.ai++
			p.stopMove(m, locales.PlayerAutoplayNothingNew(m.what()))
		default:
			p.stopMove(m, locales.PlayerAutoplayNothingNew(m.what()))
		}
	}
	// The radio asked for as the last track played may still be on its
	// way (radioahead.go).
	if !p.waitRadioAhead(seed, then) {
		p.extendWithRadio(seed, then)
	}
}

// goTo plays the entry at i, which the move m reached, unless its label,
// known or checked first, has it passed over. An entry the user chose
// plays. Going on while the network is gone, it plays the first entry
// from i that plays without it (offlineFrom). One whose recording the app
// found explicit since it was queued is passed over, while the settings
// hide explicit content, and so is a music video for its song (song.go).
func (p *Player) goTo(m *move, i int) {
	if m.dir > 0 {
		i = p.offlineFrom(i)
	}
	entry := p.s.Queue[i]
	if p.hides(entry.Track) {
		p.markExplicit(entry.Track.ID)
		p.passOver(m, entry, SkipExplicit)
		p.step(m, i+m.dir)
		return
	}
	if song := p.skippedSong(entry); song != nil {
		entry = p.replaced(entry.UID, *song, false)
		p.passOver(m, entry, entry.Skip)
		p.step(m, i+m.dir)
		return
	}
	// The label of the song it plays as is the one that counts.
	entry = p.becomes(i)
	label := LabelNone
	if !entry.Chosen && p.checks(entry.Track) {
		label = p.knownLabel(entry.Track)
	}
	switch label {
	case LabelAI:
		p.mark(entry.Track.ID)
		p.passOver(m, entry, SkipMadeWithAI)
		p.step(m, i+m.dir)
		return
	case LabelUnknown:
		p.check(m, i)
		return
	case LabelPaused:
		p.tellPaused()
	}
	p.moveTo(m, i)
}

// moveTo plays the entry at i, which the move m reached.
func (p *Player) moveTo(m *move, i int) {
	p.playAt(i, 0, !m.paused)
	p.passing.movedTo, p.passing.movedBack = p.loadToken, m.dir < 0
}

// hold stops what plays while a move checks the entry it reached: the
// current entry shows loading, and nothing it waited for comes back.
func (p *Player) hold() {
	p.loadToken++
	p.stopReadying()
	p.stopRequality()
	p.retry = retryState{}
	p.endWait()
	p.atEnd = false
	p.s.Error = ""
	p.s.Source = nil
	p.s.Buffering = true
	p.s.Loading = true
	p.loaded = false
	p.stream.Unload()
	p.emit(StateChange)
}

// passOver notes that the move m passed over the entry it, for why, to
// tell of it once a track plays; the entry the move began from isn't, nor
// an explicit song or a music video the settings hide, which the user
// knows of.
func (p *Player) passOver(m *move, it Item, why string) {
	if it.UID == m.from || why == SkipExplicit || why == SkipMusicVideo {
		return
	}
	m.passed++
	switch why {
	case SkipMadeWithAI:
		m.ai++
	case SkipBlocked:
		m.blocked++
	}
	if slices.ContainsFunc(p.passing.skipped, func(s skippedEntry) bool { return s.uid == it.UID }) {
		return
	}
	p.passing.skipped = append(p.passing.skipped, skippedEntry{uid: it.UID, title: it.Track.Title, why: why,
		spotify: it.Track.Source == media.SourceSpotify})
}

// what is the case of its notices of what the move m passed over: the
// songs YouTube labels as made with AI, with those of artists the user
// blocked ("blocked") or those they dislike ("disliked") when it passed
// over those too.
func (m *move) what() string {
	switch {
	case m.blocked > 0:
		return "blocked"
	case m.passed > m.ai:
		return "disliked"
	}
	return "ai"
}

// stopMove ends the move m, which found nothing to play past the entries
// the queue passes over: the current track stops, when it ended, or the
// move stopped it. It tells why, when the move passed over a track YouTube
// labels as made with AI: the queue passes over the tracks the user
// disliked, and the songs of artists they blocked, without a word, as
// they know them.
func (p *Player) stopMove(m *move, why string) {
	p.passing.skipped = nil
	if m.held {
		// A Spotify device left in the middle of its track pauses.
		p.connect.stop(true)
		p.s.Loading, p.s.Buffering = false, false
		p.stopAtEnd(true)
	} else {
		p.stopAtEnd(m.ended)
	}
	if why != "" && m.ai > 0 {
		p.notify(Notice{Message: why, Settings: true})
	}
}

// sounded takes in a track playing: what was passed over to reach it is
// told, in one notice, and the radios start counting again.
func (p *Player) sounded() {
	if cur, ok := p.s.Current(); ok {
		t := cur.Track
		p.passing.lastPlayed = &t
	}
	p.passing.radios = 0
	p.tellSkipped()
	// Playback that starts at bedtime starts the sleep timer (sleep.go).
	p.sleepSounded()
}

// fadingInto takes in next, after the current entry, becoming current by
// a crossfade, which the engine tells no start of: it sounds, past the
// entries the queue passed over to reach it.
func (p *Player) fadingInto(next Item) {
	// The track fading out ended, for the sleep timer (sleep.go).
	p.sleepPassed()
	q := p.s.Queue
	m := &move{dir: 1}
	for k := 1; k < len(q) && p.s.Index >= 0; k++ {
		it := q[(p.s.Index+k)%len(q)]
		if it.UID == next.UID {
			break
		}
		if it.Skip != "" {
			p.passOver(m, it, it.Skip)
		}
	}
	t := next.Track
	p.passing.lastPlayed = &t
	p.passing.radios = 0
	p.tellSkipped()
}

// tellSkipped tells, in one notice, of the entries passed over since a
// track last played, when YouTube labels one of them as made with AI.
func (p *Player) tellSkipped() {
	s := p.passing.skipped
	p.passing.skipped = nil
	ai := 0
	for _, e := range s {
		if e.why == SkipMadeWithAI {
			ai++
		}
	}
	if ai == 0 {
		return
	}
	var msg string
	switch {
	case len(s) == 1 && s[0].spotify:
		msg = locales.PlayerSkippedMadeWithAISpotify(s[0].title)
	case len(s) == 1:
		msg = locales.PlayerSkippedMadeWithAI(s[0].title)
	case ai < len(s):
		msg = locales.PlayerSkippedSongsDislikedOrAI(len(s))
	default:
		msg = locales.PlayerSkippedSongsAI(len(s))
	}
	p.notify(Notice{Message: msg, Settings: true})
}

// allPassedOver tells why the queue would pass over every entry of items,
// for a list played whose tracks it all passes over.
func allPassedOver(items []Item) string {
	if why := explicitPassedOver(items); why != "" {
		return why
	}
	if why := videosPassedOver(items); why != "" {
		return why
	}
	if why := blockedPassedOver(items); why != "" {
		return why
	}
	ai := 0
	for _, it := range items {
		if it.Skip == SkipMadeWithAI {
			ai++
		}
	}
	switch {
	case ai == 0:
		return locales.PlayerAllDisliked()
	case ai == len(items):
		return locales.PlayerAllMadeWithAI()
	}
	return locales.PlayerAllDislikedOrAI()
}

// leave moves on from the current entry, which the queue now passes over,
// to the next it doesn't, playing or paused as the current one was. At the
// end of the queue the current track stops, and the radio autoplay adds,
// from the last entry the queue doesn't pass over, carries on.
func (p *Player) leave() {
	m, at := p.moveOn(false)
	m.paused = !(p.s.Playing || p.s.Loading || p.s.Waiting && p.s.WillPlay)
	m.leaving = true
	p.step(m, at+1)
}
