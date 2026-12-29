package player

// Crossfades past the silence at the songs' ends, and Automix (#551): the
// app measures the end of the song that plays and the start of the next
// (Mixer), from what is downloaded of them, and the player plans with
// them how the one blends into the other (automix.Make): a fade past the
// silence, as every crossfade has once both are measured, or with Automix
// on, a blend on the beat, at one tempo where it can. Until a song is
// measured, the fade starts as before.
//
// A plan's blend starts at a time of the song that plays: a few seconds
// before it, the player tells the engine that time (audio.Cue's At), the
// engine starts the blend there, within a quantum, and tells Mixed, at
// which the next entry becomes current. A Stream that can't start one at
// a time has the player start it as the time it hears reaches it, and no
// loop mix (#653), which loops the song that plays from that time. A seek
// calls off a blend that waits, and ends one under way.
//
// Whether two songs get a loop mix depends on their lyrics, which tell
// when they sing: with Automix on, the seek bars mark the blend once the
// lyrics of both songs answered too, so that what the mark shows is what
// plays. Match keys moves the pitch of the song that plays through a
// blend on the beat when their keys clash, when both play on the same
// tape, as their keys are heard alike then.

import (
	"context"
	"math"
	"net/url"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/media"
)

// Mixer is what the player asks of the app of the ends of songs, when its
// Services have it too: without, every crossfade starts as before.
type Mixer interface {
	// Measure measures the start or the end of the song src plays, whose
	// audio url plays, as part says, reading only what is downloaded of
	// it: it fails when it can't, as when the bytes it needs haven't come.
	Measure(ctx context.Context, src Source, url string, part automix.Part) (automix.Edge, error)
	// Measured is Measure without reading the audio: false when it would
	// have to.
	Measured(src Source, url string, part automix.Part) (automix.Edge, bool)
}

// Sung is what the player asks of the app of when songs sing, for Automix
// to keep two songs' voices apart, and to loop their bars without
// singing, when its Services have it too.
type Sung interface {
	// Vocals returns when track sings, as its lyrics tell: unknown when
	// they aren't synced, nor mark it instrumental.
	Vocals(ctx context.Context, track media.Track) (automix.Vocals, error)
}

// MixScheduler is a Stream that starts a crossfade as the track that
// plays reaches its Cue's At, and tells Mixed then, as the engine does
// (audio.MixEvents): without, or while it says it can't, the player starts
// each crossfade as the time it hears reaches it.
type MixScheduler interface {
	SchedulesMixes() bool
}

// Mix is how the current entry blends into the next one, as the State
// tells it.
type Mix struct {
	automix.Plan
	// UID is the entry it is of.
	UID string
	// Measured is set once both songs are measured: the seek bars mark
	// where the blend starts then, and the last beats before it count down.
	Measured bool
	// Tempo is the tempo of the song that plays at its end, in beats a
	// minute, as measured: 0 while it isn't, or isn't clear.
	Tempo float64
}

// Countdown returns how many of the song's beats are left before the
// blend starts, at position, while they are countdownBeats or fewer: 0
// when the blend isn't on its beats, or further off.
func (m Mix) Countdown(position time.Duration) int {
	if !m.Measured || m.Beat <= 0 || m.Kind == automix.Fade || position >= m.Out {
		return 0
	}
	left := int((m.Out - position + m.Beat - 1) / m.Beat)
	if left > countdownBeats {
		return 0
	}
	return left
}

const (
	// countdownBeats is how many beats before a blend count down.
	countdownBeats = 16
	// mixLead is how long, heard, before a blend starts the player tells
	// the engine when it does.
	mixLead = 3 * time.Second
	// mixGlide is how long the song matched to the tempo of the one before
	// takes to glide back to its own speed, once the blend ended.
	mixGlide = 8 * time.Second
	// measureAgain is how long the player waits to measure a song again
	// whose bytes hadn't all come.
	measureAgain = 5 * time.Second
	// keptEdges is how many songs' ends the player keeps.
	keptEdges = 8
)

// mixState is what the player keeps of the songs' ends and the blends.
type mixState struct {
	// edges are the ends measured, asking those asked for, and held those
	// that failed, until when they're tried again.
	edges  map[mixKey]automix.Edge
	asking map[mixKey]bool
	held   map[mixKey]time.Time
	// vocals are when songs sing, by track ID, unknown for those whose
	// lyrics failed, and singing those asked.
	vocals  map[string]automix.Vocals
	singing map[string]bool
	// waiting is the blend the engine was told to start at a time of the
	// track that plays, until it tells Mixed.
	waiting *waitingMix
	// second is the entry after the next whose start was asked for.
	second string
}

// mixKey is an end of a song, by the URL of its audio.
type mixKey struct {
	url  string
	part automix.Part
}

// waitingMix is a blend that waits for its time: into the entry of uid,
// while it is of track, whose stream src the engine plays at url, over fade,
// told during the load of token.
type waitingMix struct {
	uid, track, url string
	src             Source
	fade            time.Duration
	token           int
}

// mixer returns the app's Mixer, if its services have it.
func (p *Player) mixer() (Mixer, bool) {
	m, ok := p.svc.(Mixer)
	return m, ok
}

// schedules reports whether the stream starts a crossfade at a time of
// the track that plays.
func (p *Player) schedules() bool {
	s, ok := p.stream.(MixScheduler)
	return ok && s.SchedulesMixes()
}

// keyOf is the key of part of the song whose audio url plays: a retry's
// query, which loads the same audio again, isn't part of it.
func keyOf(u string, part automix.Part) mixKey {
	if parsed, err := url.Parse(u); err == nil {
		parsed.RawQuery = ""
		u = parsed.String()
	}
	return mixKey{url: u, part: part}
}

// fadeOrMix crossfades from entry, the current one, at pos of a length of
// dur, into next, over fade, heard, or as the plan of their ends has it,
// once one of them is measured; and tells the state the plan.
func (p *Player) fadeOrMix(entry, next Item, pos, dur, fade time.Duration) {
	p.measureAhead(entry, next)
	plan, measured, ok := p.planFor(entry, next, dur, fade)
	// A fade, as a blend, waits for a track long enough for it, as before.
	if ok && (plan.Kind == automix.Fade && p.heard(dur) <= 3*fade || p.heard(plan.Out) < plan.Fade) {
		ok = false
	}
	if !ok {
		p.unmix()
		if !p.crossfading && !p.paused && p.heard(p.endOf(dur)-pos) <= fade && p.heard(dur) > 3*fade {
			p.crossfadeTo(next, fade)
		}
		return
	}
	p.showMix(entry, plan, measured)
	if p.crossfading || p.paused {
		return
	}
	switch left := p.heard(plan.Out - pos); {
	case pos > plan.Out+time.Second:
		// Too late for the blend's start, as after a seek: a fade from
		// here to where it ends, while there's time.
		late := plan
		late.Kind, late.Out, late.Fade = automix.Fade, pos, p.heard(plan.End-pos)
		if late.Fade >= time.Second {
			p.fadeTo(next, late.Fade, &late)
		}
	case p.schedules() && left <= mixLead:
		p.fadeTo(next, plan.Fade, &plan)
	case left <= 0:
		p.fadeTo(next, plan.Fade, &plan)
	}
}

// planFor plans how entry, the current one, of a length of dur, blends
// into next, from what is measured of them, and reports whether both are
// measured: false when neither is, as the fade starts as before then.
func (p *Player) planFor(entry, next Item, dur, fade time.Duration) (automix.Plan, bool, bool) {
	if _, ok := p.mixer(); !ok || p.s.Source == nil || p.ahead.uid != next.UID || p.ahead.url == "" {
		return automix.Plan{}, false, false
	}
	outEdge, outOk := p.mix.edges[keyOf(p.audioOf(*p.s.Source), automix.End)]
	inEdge, inOk := p.mix.edges[keyOf(p.ahead.url, automix.Start)]
	if !outOk && !inOk {
		return automix.Plan{}, false, false
	}
	set := p.svc.Settings()
	ov, nv := p.mix.vocals[entry.Track.ID], p.mix.vocals[next.Track.ID]
	out := automix.Song{Length: dur, Speed: p.s.Speed, Vocals: ov.Spans, VocalsKnown: ov.Known}
	if outOk {
		// A part passed over that ends the song ends it where it starts.
		if end := p.endOf(dur); end < outEdge.Sound {
			outEdge.Sound = end
		}
		out.Edge = &outEdge
	}
	// Both songs' speeds are those heard, a sound mood's tape in them
	// (mood.go), as the blend matches their beats as heard.
	mood := p.nextMood(next.Track)
	in := automix.Song{Length: ms(next.Track.DurationMs), Speed: rateOf(speedOf(set, next.Track, false), mood),
		Vocals: nv.Spans, VocalsKnown: nv.Known}
	if inOk {
		in.Edge = &inEdge
		in.Length = max(in.Length, inEdge.To)
	}
	// Keys match as heard only on the same tape: a sound mood's moves a
	// song's pitch by no whole semitones.
	o := automix.Options{Automix: set.Automix, Bars: set.AutomixBars, Fade: fade, Loops: p.schedules(),
		MatchKeys: set.AutomixKeys && p.s.Shift == shiftOf(mood)}
	plan := automix.Make(out, in, o)
	measured := outOk && inOk
	if set.Automix && measured {
		p.askVocals(entry.Track)
		p.askVocals(next.Track)
		_, a := p.mix.vocals[entry.Track.ID]
		_, b := p.mix.vocals[next.Track.ID]
		measured = a && b
	}
	return plan, measured, true
}

// showMix tells the state how the current entry blends into the next.
func (p *Player) showMix(entry Item, plan automix.Plan, measured bool) {
	m := &Mix{Plan: plan, UID: entry.UID, Measured: measured}
	if e, ok := p.mix.edges[keyOf(p.audioOf(*p.s.Source), automix.End)]; ok && e.Grid.Ok() && e.Grid.Confidence >= automix.BeatConfidence {
		m.Tempo = e.Grid.Tempo()
	}
	if old := p.s.Mix; old != nil && *old == *m {
		return
	}
	p.s.Mix = m
	p.emit(StateChange)
}

// unmix tells the state no blend is planned.
func (p *Player) unmix() {
	if p.s.Mix != nil && p.mix.waiting == nil {
		p.s.Mix = nil
		p.emit(StateChange)
	}
}

// measureAhead has the app measure the end of the current entry's song,
// and the start and end of the next one's, once the engine holds its
// audio, as they're downloaded.
func (p *Player) measureAhead(entry, next Item) {
	m, ok := p.mixer()
	if !ok {
		return
	}
	if src := p.s.Source; src != nil && p.loaded && !p.s.Live {
		p.measure(m, *src, p.audioOf(*src), automix.End)
	}
	if p.ahead.uid == next.UID && p.ahead.url != "" {
		p.measure(m, p.ahead.src, p.ahead.url, automix.Start)
		p.measure(m, p.ahead.src, p.ahead.url, automix.End)
		p.measureSecond(m, next)
	}
}

// measureSecond has the app measure the start of the song after next,
// once, when its audio is on the computer already: nothing is downloaded
// for it, on a metered connection or not.
func (p *Player) measureSecond(m Mixer, next Item) {
	o, ok := p.svc.(Offline)
	i := p.indexOf(next.UID)
	if !ok || i < 0 {
		return
	}
	for j := i + 1; j < len(p.s.Queue); j++ {
		second := p.s.Queue[j]
		if second.Skip != "" {
			continue
		}
		if spoken(second.Track) || p.mix.second == second.UID || !p.playsKept(o, second) {
			return
		}
		p.mix.second = second.UID
		t, _ := p.fetched(second)
		await(p, func(ctx context.Context) (Source, error) { return p.svc.Prepare(ctx, t) }, func(src Source, err error) {
			if err == nil && src.Mode == ModeStream && !src.Live && src.URL != "" {
				p.measure(m, src, src.audio(p.surround), automix.Start)
			}
		})
		return
	}
}

// measure has the app measure part of the song src plays at u, unless the
// player knows it, asks already, or waits to ask again.
func (p *Player) measure(m Mixer, src Source, u string, part automix.Part) {
	st := &p.mix
	key := keyOf(u, part)
	if _, ok := st.edges[key]; ok || st.asking[key] {
		return
	}
	if until, ok := st.held[key]; ok && time.Now().Before(until) {
		return
	}
	if e, ok := m.Measured(src, u, part); ok {
		p.keepEdge(key, e)
		return
	}
	if st.asking == nil {
		st.asking, st.held = map[mixKey]bool{}, map[mixKey]time.Time{}
	}
	st.asking[key] = true
	await(p, func(ctx context.Context) (automix.Edge, error) { return m.Measure(ctx, src, u, part) }, func(e automix.Edge, err error) {
		delete(p.mix.asking, key)
		if err != nil {
			p.mix.held[key] = time.Now().Add(measureAgain)
			return
		}
		delete(p.mix.held, key)
		p.keepEdge(key, e)
	})
}

// keepEdge keeps what was measured of an end of a song: keptEdges of
// them at most, the current and next entries' first.
func (p *Player) keepEdge(key mixKey, e automix.Edge) {
	st := &p.mix
	if st.edges == nil {
		st.edges = map[mixKey]automix.Edge{}
	}
	st.edges[key] = e
	if len(st.edges) <= keptEdges {
		return
	}
	keep := map[string]bool{p.ahead.url: true}
	if p.s.Source != nil {
		keep[keyOf(p.audioOf(*p.s.Source), 0).url] = true
	}
	keep[keyOf(p.ahead.url, 0).url] = true
	for k := range st.edges {
		if !keep[k.url] && k != key {
			delete(st.edges, k)
		}
	}
}

// askVocals has the app tell when track sings, once: unknown when it
// can't, as without Services that tell, or lyrics.
func (p *Player) askVocals(track media.Track) {
	s, ok := p.svc.(Sung)
	st := &p.mix
	if st.singing[track.ID] {
		return
	}
	if _, ok := st.vocals[track.ID]; ok {
		return
	}
	if st.singing == nil {
		st.singing = map[string]bool{}
	}
	if st.vocals == nil {
		st.vocals = map[string]automix.Vocals{}
	}
	p.keepVocals()
	if !ok {
		st.vocals[track.ID] = automix.Vocals{}
		return
	}
	st.singing[track.ID] = true
	await(p, func(ctx context.Context) (automix.Vocals, error) { return s.Vocals(ctx, track) }, func(v automix.Vocals, err error) {
		delete(p.mix.singing, track.ID)
		if err != nil {
			v = automix.Vocals{}
		}
		p.mix.vocals[track.ID] = v
	})
}

// keepVocals keeps when keptEdges songs sing at most: the current entry's
// and the next one's first.
func (p *Player) keepVocals() {
	st := &p.mix
	if len(st.vocals) < keptEdges {
		return
	}
	keep := map[string]bool{}
	if cur, ok := p.s.Current(); ok {
		keep[cur.Track.ID] = true
	}
	if i := p.s.nextIndex(); i >= 0 {
		keep[p.s.Queue[i].Track.ID] = true
	}
	for id := range st.vocals {
		if !keep[id] {
			delete(st.vocals, id)
		}
	}
}

// mixCue is how the engine starts next as plan has it: from its start, at
// its speed, in its sound mood, blended as the plan's kind asks, and at the
// plan's time of the track that plays when at is set. The speed of a
// Matched blend is heard, as the plan matches the beats heard: the engine
// takes it under the mood's tape (mood.go).
func (p *Player) mixCue(plan automix.Plan, next Item, at bool) audio.Cue {
	t := next.Track
	mood := p.nextMood(t)
	c := audio.Cue{Start: plan.In, Speed: speedOf(p.svc.Settings(), t, false), Track: &t, Mood: mood,
		Album: p.withinAlbum(next.UID)}
	if at {
		c.At = plan.Out
	}
	switch plan.Kind {
	case automix.Matched:
		c.Blend = &audio.Blend{Speed: plan.Speed / shiftOf(mood), Glide: mixGlide, Swap: plan.Swap, SwapFor: plan.SwapFor}
	case automix.OnBeat:
		c.Blend = &audio.Blend{Sweep: true}
	case automix.Loops:
		l := plan.Loop
		c.Blend = &audio.Blend{Loops: &audio.Loops{
			Out: audio.Loop{Bars: l.Bars, Beat: plan.Beat}, In: audio.Loop{Bars: l.NextBars, Beat: l.NextBeat, Per: l.Per},
			Enter: automix.LoopEnter, Glide: l.Glide, Leave: automix.LoopLeave, Settle: automix.LoopSettle,
		}}
	}
	// Match keys: the song that plays moves its pitch through the blend.
	if c.Blend != nil && plan.Shift != 0 {
		c.Blend.Pitch = math.Pow(2, float64(plan.Shift)/12)
	}
	return c
}

// awaitMix keeps the blend into next, of src at url, over fade, which the
// engine waits to start, until it tells Mixed: a load meanwhile, which
// calls it off, or a seek, lets it go.
func (p *Player) awaitMix(next Item, src Source, url string, fade time.Duration) {
	w := &waitingMix{uid: next.UID, track: next.Track.ID, url: url, src: src, fade: fade, token: p.loadToken}
	p.mix.waiting = w
	var check func()
	check = func() {
		if p.mix.waiting != w {
			return
		}
		if w.token != p.loadToken {
			p.mix.waiting = nil
			p.crossfading = false
			return
		}
		p.after(fadeCheck, check)
	}
	p.after(fadeCheck, check)
}

// Mixed takes in the engine starting the blend it waited to start, into
// the track of url, as audio.MixEvents.
func (p *Player) Mixed(url string) { p.do(func() { p.onMixed(url) }) }

var _ audio.MixEvents = (*Player)(nil)

// onMixed takes the next entry, whose audio at url the engine fades in
// now, as the current one, as crossfadeTo does once its blend starts. One
// the player no longer waits for, as after a load, changes nothing; when
// the entry went meanwhile, the queue moves on as at the end of the track.
func (p *Player) onMixed(url string) {
	w := p.mix.waiting
	if w == nil || w.url != url || w.token != p.loadToken || !p.loaded || p.out.Stream != nil {
		return
	}
	p.mix.waiting = nil
	p.after(w.fade, p.fadeEnded)
	i := p.indexOf(w.uid)
	if i < 0 || p.s.Queue[i].Skip != "" || p.s.Queue[i].Track.ID != w.track {
		p.onEnded()
		return
	}
	p.becomeCurrent(i, p.s.Queue[i], w.src)
	p.paused = false
	p.playsAudio(url, w.src)
	p.readySurround()
}

// mixSought takes in a seek: a blend the engine waited to start is called
// off, and the player plans it again from where the track plays.
func (p *Player) mixSought() {
	if p.mix.waiting != nil {
		p.mix.waiting = nil
		p.crossfading = false
	}
}

// nextAudio returns the URL of the audio of src, the next entry's stream,
// as audioOf will once it is current (becomeCurrent): its 5.1 audio once
// it's ready, while the settings ask for it.
func (p *Player) nextAudio(src Source) string {
	if r, ok := p.surrounds(); ok {
		if src.SurroundURL != "" && p.surround && r.SurroundReady(src) {
			return src.SurroundURL
		}
		return src.URL
	}
	return src.audio(p.surround)
}
