package app

// Make host (#734): the room this computer hosts moves to one of its
// guests, if the others can reach it (internal/room's MakeHost). Asked to
// host, a guest opens a room of its own, which keeps the places of the
// others and of the host; once all reach it, it hosts the room: its player
// takes the room's queue, where it plays, and the others, the old host
// too, come back to it by their keys, as after a drop.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/locales"
)

// CanHost reports whether the guest of key can host the room this
// computer hosts: it is here, and its MixMusic can.
func (rs *Rooms) CanHost(key string) bool {
	h, fp, ok := rs.member(key)
	return ok && h.server.CanHost(fp)
}

// Moving returns the name of the guest the room moves to, while it does.
func (rs *Rooms) Moving() (string, bool) {
	if h := rs.a.hostedRoom(); h != nil {
		return h.server.Moving()
	}
	return "", false
}

// MakeHost moves the room this computer hosts to the guest of key, if the
// others can reach it: this computer is then a guest of it. What became of
// it comes as a note.
func (rs *Rooms) MakeHost(key string) error {
	a := rs.a
	h, fp, ok := rs.member(key)
	if !ok {
		return errCantHost
	}
	err := h.server.MakeHost(fp, func(m room.Move, err error) {
		if err != nil {
			log.Printf("mixmusic: room: not moved: %v", err)
			a.notifyRooms(locales.RoomNoteStays(RoomErrorText(err)))
			return
		}
		go a.movedTo(h, m)
	})
	switch {
	case err == nil:
		a.notifyRooms("")
	case errors.Is(err, room.ErrMoving):
		return errMoving
	case errors.Is(err, room.ErrCantHost):
		return errCantHost
	}
	return err
}

// The errors of Make host, in the interface's words.
var (
	errCantHost = errors.New("That guest can't host the room now: they may be away, or their MixMusic older")
	errMoving   = errors.New("The room moves to another guest already")
)

// movedTo takes in that the room h moved to m: this computer hosts it no
// more, and comes back to it as a guest, by its key; the queue it played
// is the user's own, which comes back as they leave.
func (a *App) movedTo(h *hostedRoom, m room.Move) {
	r := &a.room
	r.mu.Lock()
	if r.hosted != h {
		r.mu.Unlock()
		return
	}
	r.hosted = nil
	r.mu.Unlock()
	r.held.release(true)
	h.close()
	g := &guestRoom{id: m.Key.ID(), name: m.Name, key: m.Key, hasKey: true, step: RoomAway, hint: m.Addr, own: a.keepOwnQueue()}
	// The chat so far stays on its page (roomchat.go).
	g.chat.add(h.server.Chat())
	g.chat.on = true
	r.mu.Lock()
	r.guest = g
	r.mu.Unlock()
	log.Printf("mixmusic: room: moved to %s", m.Name)
	a.notifyRooms(locales.RoomNoteMovedAway(shownName(m.Name)))
	go a.comeBack(g)
}

// The host's asks that this computer host its room: the user has
// hostAskFor to answer, less than the host waits, and a host asks once
// each hostAskEvery at most. Tests shorten them.
var (
	hostAskFor   = room.AnswerFor * 5 / 6
	hostAskEvery = time.Minute
)

// maxDeclines is how many asks of a host the user declines, or leaves
// unanswered, before that host's asks are declined unasked, for the rest
// of the stay.
const maxDeclines = 2

// hostAsk is the host's ask, in session, that this computer host its
// room, which keeps seats, while it waits for the user.
type hostAsk struct {
	session *room.Session
	seats   room.Seats
	timer   *time.Timer
}

// askToHost asks the user whether this computer hosts the room of g, as
// its host asks in the session s: it declines at once a host that asks
// again within hostAskEvery, and after hostAskFor.
func (a *App) askToHost(g *guestRoom, s *room.Session, seats room.Seats) {
	r := &a.room
	r.mu.Lock()
	ok := r.guest == g && g.session == s && g.step == RoomIn && r.hosted == nil && g.pending == nil && g.ask == nil &&
		time.Since(g.askedAt) >= hostAskEvery && g.declined < maxDeclines
	var ask *hostAsk
	if ok {
		ask = &hostAsk{session: s, seats: seats}
		ask.timer = time.AfterFunc(hostAskFor, func() { a.answerHost(g, ask, false, true) })
		g.ask, g.askedAt = ask, time.Now()
	}
	name := g.name
	r.mu.Unlock()
	if !ok {
		_ = s.DeclineHost()
		return
	}
	log.Printf("mixmusic: room: %s asks this computer to host the room", name)
	a.roomAsks(locales.RoomNoteAskHost(shownName(name)))
}

// answerHost answers the host's ask, opening a room for the room of g to
// move to, if yes: a no counts against the host, when the user said it or
// let the ask go unanswered, not when the host took it back.
func (a *App) answerHost(g *guestRoom, ask *hostAsk, yes, counts bool) {
	r := &a.room
	r.mu.Lock()
	mine := g.ask == ask
	if mine {
		g.ask = nil
		ask.timer.Stop()
		if !yes && counts {
			g.declined++
		}
	}
	r.mu.Unlock()
	if !mine {
		return
	}
	a.notifyRooms("")
	if !yes {
		_ = ask.session.DeclineHost()
		return
	}
	a.hostAsked(g, ask.session, ask.seats)
}

// HostAsk returns the name of the host of the room this computer is in,
// while it asks this computer to host the room, which the user answers
// with AnswerHost.
func (rs *Rooms) HostAsk() (string, bool) {
	r := &rs.a.room
	r.mu.Lock()
	defer r.mu.Unlock()
	g := r.guest
	if g == nil || g.ask == nil || g.ask.session != g.session || g.step != RoomIn {
		return "", false
	}
	return g.name, true
}

// AnswerHost answers the host's ask that this computer host the room:
// it opens a room for the room to move to, if yes.
func (rs *Rooms) AnswerHost(yes bool) {
	r := &rs.a.room
	r.mu.Lock()
	g := r.guest
	var ask *hostAsk
	if g != nil {
		ask = g.ask
	}
	r.mu.Unlock()
	if ask != nil {
		go rs.a.answerHost(g, ask, yes, true)
	}
}

// hostAsked opens a room for the room of g to move to, which keeps seats,
// and tells its host where, in the session s; it closes once the room
// stays where it is, or by itself after a while.
func (a *App) hostAsked(g *guestRoom, s *room.Session, seats room.Seats) {
	r := &a.room
	r.mu.Lock()
	ok := r.guest == g && g.session == s && r.hosted == nil && g.pending == nil
	r.mu.Unlock()
	if !ok {
		_ = s.Hosting(0)
		return
	}
	h, port, err := a.openRoom(&seats)
	if err != nil {
		log.Printf("mixmusic: room: can't host: %v", err)
		_ = s.Hosting(0)
		return
	}
	r.mu.Lock()
	if r.guest != g || g.session != s || r.hosted != nil || g.pending != nil {
		r.mu.Unlock()
		h.close()
		_ = s.Hosting(0)
		return
	}
	g.pending = h
	r.mu.Unlock()
	time.AfterFunc(2*room.MoveFor, func() { a.unhost(g, h) })
	// Where the room is reached from outside the network, as the router
	// forwards a port, which may be another: the guests outside reach it
	// there (#562).
	if err := s.Hosting(port, a.reachAddrs(moveReachWait)...); err != nil {
		a.unhost(g, h)
	}
}

// moveReachWait is how long a room opened for a move waits, at most, for
// the routers to answer, before it tells the host where it listens.
const moveReachWait = 5 * time.Second

// unhost closes h, the room opened for the room of g to move to, unless it
// hosts it now.
func (a *App) unhost(g *guestRoom, h *hostedRoom) {
	r := &a.room
	r.mu.Lock()
	mine := g.pending == h
	if mine {
		g.pending = nil
	}
	r.mu.Unlock()
	if mine {
		h.close()
	}
}

// reachFailsAfter is how long after the host asked a guest tells it
// doesn't reach the room it moves to: however soon it knew, so that the
// host learns nothing of the address by when it's told. Tests shorten it.
var reachFailsAfter = 3 * time.Second

// reachGate lets a guest try the room its host moves to once each MoveFor
// at most, so that a host can't have it knock at address after address.
type reachGate struct {
	mu   sync.Mutex
	last time.Time
}

// take reports whether a try may start at now, and counts it.
func (g *reachGate) take(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.last.IsZero() && now.Sub(g.last) < room.MoveFor {
		return false
	}
	g.last = now
	return true
}

// reach tells the host, with answer, whether this computer reaches the
// room of key it moves to: where discovery finds it, or at addr. Its tries
// all end by reachFailsAfter after the ask, as a no comes then, whether
// nothing listened there or nothing answered.
func (a *App) reach(answer func(bool) error, key remote.Fingerprint, addr string) {
	ctx, cancel := context.WithTimeout(context.Background(), reachFailsAfter)
	defer cancel()
	got := make(chan bool, 1)
	go func() { got <- a.reaches(ctx, key, addr) }()
	select {
	case ok := <-got:
		if ok {
			_ = answer(true)
			return
		}
		<-ctx.Done()
	case <-ctx.Done():
	}
	_ = answer(false)
}

// reaches reports whether this computer reaches the room of key, by ctx:
// where discovery finds it, or at addr.
func (a *App) reaches(ctx context.Context, key remote.Fingerprint, addr string) bool {
	id, err := a.identity(true)
	if err != nil {
		return false
	}
	try := func(at string) bool { return ctx.Err() == nil && a.roomGuest(id).Reach(ctx, at, key) == nil }
	ok := false
	if f, found := a.foundRoom(key.ID(), true); found {
		for _, at := range append([]string{f.Addr}, f.Others...) {
			if ok = try(at); ok {
				break
			}
		}
	}
	if !ok && addr != "" {
		ok = try(addr)
	}
	return ok
}

// watchMove has this computer, a guest of the room of g in the session s,
// open a room for it to move to, or try to reach the one it moves to, as
// its host asks, until the session ends: one try each MoveFor at most,
// whatever the host asks. What the host asked as this computer joined,
// before the watch, is taken too: the session keeps each ask until it's
// taken, once.
func (a *App) watchMove(g *guestRoom, s *room.Session) {
	var reaching reachGate
	take := func() {
		for _, e := range s.TakeMoveAsks() {
			switch e.Kind {
			case room.HostAsked:
				go a.askToHost(g, s, e.Seats)
			case room.Reach:
				if reaching.take(time.Now()) {
					go a.reach(s.Reached, e.Key, e.Addr)
				}
			}
		}
	}
	defer take()
	s.Watch(func(e room.Event) {
		switch e.Kind {
		case room.HostAsked, room.Reach:
			take()
		case room.Unhosted:
			r := &a.room
			r.mu.Lock()
			h, ask := g.pending, g.ask
			r.mu.Unlock()
			if h != nil {
				go a.unhost(g, h)
			}
			if ask != nil && ask.session == s {
				go a.answerHost(g, ask, false, false)
			}
		}
	})
}

// moved takes in that the room of g moved to m, as its session s ended:
// this computer hosts it, when m is it, or comes back to its new host by
// its key, as after a drop.
func (a *App) moved(g *guestRoom, s *room.Session, m room.Move) {
	if id := a.remote.id.Load(); id != nil && id.Fingerprint() == m.Key {
		a.hostMoved(g, s)
		return
	}
	log.Printf("mixmusic: room: moved to %s", m.Name)
	if a.setGuest(g, func() {
		g.id, g.name, g.key, g.hasKey, g.hint = m.Key.ID(), m.Name, m.Key, true, m.Addr
		g.declined, g.askedAt = 0, time.Time{} // of another host
		g.step, g.session, g.tries = RoomAway, nil, 0
	}) {
		a.notifyRooms(locales.RoomNoteMoved(shownName(m.Name)))
		go a.comeBack(g)
	}
}

// hostMoved has this computer host the room of g, which moved to it as
// its session s with the old host ended: its player takes the room's
// queue, where the old host played it, and the user's own queue from
// before they joined goes, as the room's is now theirs.
func (a *App) hostMoved(g *guestRoom, s *room.Session) {
	r := &a.room
	r.mu.Lock()
	h := g.pending
	if r.guest != g || h == nil || r.hosted != nil {
		r.mu.Unlock()
		g.end(a, room.ErrEnded)
		return
	}
	g.pending = nil
	r.guest, r.hosted = nil, h
	f, retry, cancel, chat := g.follow, g.retry, g.cancel, g.chat.lines
	g.follow, g.own, g.retry, g.session = nil, nil, nil, nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if retry != nil {
		retry.Stop()
	}
	if f != nil {
		f.stop()
	}
	a.takeRoom(s)
	// The chat so far goes on here (roomchat.go).
	h.server.KeepChat(chat)
	// The others come back to it from now on.
	h.server.Open()
	log.Print("mixmusic: room: hosting the room that moved here")
	a.notifyRooms(locales.RoomNoteYouHost())
}

// takeRoom has the player take the queue of the room of s, where its host
// played it last.
func (a *App) takeRoom(s *room.Session) {
	p := a.goPlayer.Load()
	if p == nil {
		return
	}
	q := s.Queue()
	st, _ := s.State()
	var tracks []media.Track
	index := 0
	for i, qt := range q.Tracks {
		t, ok := a.roomTrack(qt)
		if !ok {
			continue
		}
		if i <= q.Index {
			index = len(tracks)
		}
		tracks = append(tracks, t)
	}
	if len(tracks) == 0 {
		return
	}
	at := st.Position
	if off, ok := s.Offset(); ok && !st.Live {
		at = st.Playhead().PositionAt(s.Now() + off)
	}
	repeat := player.RepeatOff
	switch st.Repeat {
	case "all":
		repeat = player.RepeatAll
	case "one":
		repeat = player.RepeatOne
	}
	p.TakeOver(tracks, index, at, st.Playing, st.Shuffle, repeat)
}

// openRoom opens a room on the network, as Start does, of a new code and
// invite link, which keeps seats, and returns it and its port: the caller
// makes it the room this computer hosts, or closes it.
func (a *App) openRoom(seats *room.Seats) (*hostedRoom, int, error) {
	id, err := a.identity(true)
	if err != nil {
		return nil, 0, err
	}
	code, err := room.NewCode()
	if err != nil {
		return nil, 0, err
	}
	secret, err := room.NewSecret()
	if err != nil {
		return nil, 0, err
	}
	o := a.roomOptions()
	ln, err := o.Listen()
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", errRoomListen, err)
	}
	h := &hostedRoom{key: id.Fingerprint(), code: code, link: room.Invite{Code: code, Host: id.Fingerprint(), Secret: secret}.Link(), told: time.Now()}
	srv := &room.Server{Identity: id, Name: a.roomName(), Code: code, Secret: secret, Host: roomHostPlayer{a}, Clock: a.roomClock(),
		Timing: o.Timing, Nearby: &a.room.far.near, Changed: func() { a.roomChanged(h) }, Guessing: func() { a.notifyRooms(locales.RoomNoteGuessed()) }, Guests: a.roomGuests(), Seats: seats}
	h.server = srv
	go func() {
		if err := srv.Serve(ln); err != nil {
			log.Printf("mixmusic: room: %v", err)
		}
	}()
	port := 0
	if addr, ok := ln.Addr().(*net.TCPAddr); ok {
		port = addr.Port
	}
	stop, err := o.Discovery.Announce(room.Announcement{ID: id.Fingerprint().ID(), Name: srv.Name, Port: port})
	if err != nil {
		srv.Close()
		return nil, 0, fmt.Errorf("%w: %w", errRoomAnnounce, err)
	}
	h.unannounce = stop
	return h, port, nil
}
