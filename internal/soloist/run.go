package soloist

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
)

const (
	// exitExpired is how a build past its 90 days ends.
	exitExpired = 10
	// maxFailures is how many times a build may end by itself, or not start,
	// before a track played with it, until the one before takes over.
	maxFailures = 2
	// keyTimeout is how long it may take the listener's key.
	keyTimeout = 15 * time.Second
	// cacheMB is the most of Soloist's cache, which has no limit else.
	cacheMB = 512
)

// They are variables for tests.
var (
	// startTimeout is how long Soloist may take to answer once it started:
	// it takes a fifth of a second.
	startTimeout = 15 * time.Second
	// idleStop is how long Soloist stays once nobody needs it, for the next
	// track to start at once: it uses 1% of a processor's core as it waits.
	idleStop = 5 * time.Minute
	// stopPatience is how long it may take to end when asked.
	stopPatience = 3 * time.Second
)

// process is a Soloist that runs.
type process struct {
	build Build
	cmd   *exec.Cmd
	// addr is where it answers, once ready closes.
	addr string
	// ended closes as it ended, and err tells how since.
	ended chan struct{}
	err   error
	// stopped is why MixMusic ended it, if it did, and answered tells that it
	// ran well, both under Manager.mu.
	stopped  error
	answered bool
	// started is when it started, and audio how it sounds.
	started time.Time
	audio   Audio
}

// Session is a need of Soloist, which runs until the last one's Release.
type Session struct {
	// Addr is the host and port of Soloist's WebSocket API.
	Addr string
	// Ended closes if Soloist ends before that.
	Ended <-chan struct{}

	m    *Manager
	p    *process
	once sync.Once
}

// Use starts Soloist, unless it runs, and keeps it running until the
// session's Release. A build past its days is changed for a newer one first,
// and one that fails for the one before it. ctx bounds all of it.
func (m *Manager) Use(ctx context.Context) (_ *Session, err error) {
	ctx, done := m.starts.under(ctx)
	defer done(&err)
	if err := m.starting.take(ctx); err != nil {
		return nil, err
	}
	defer m.starting.give()
	m.mu.Lock()
	m.uses++
	if m.idle != nil {
		m.idle.Stop()
		m.idle = nil
	}
	p := m.proc
	ending := p != nil && p.stopped != nil
	m.mu.Unlock()
	// One started with other Audio than now ends, whoever else needs it:
	// they see it end, as when it fails.
	if p != nil && !ending && m.Audio != nil && p.audio != m.audio() {
		m.mu.Lock()
		wait := func() {}
		if m.proc == p {
			wait = m.end(p)
		}
		m.mu.Unlock()
		wait()
		ending = true
	}
	if ending {
		select {
		case <-p.ended:
		case <-ctx.Done(): // as start finds out
		}
		p = nil
	}
	if p == nil {
		if p, err = m.start(ctx); err != nil {
			m.release()
			return nil, err
		}
	}
	return &Session{Addr: p.addr, Ended: p.ended, m: m, p: p}, nil
}

// Started is when the session's Soloist started: one that just did signs in
// again with the account it keeps, which takes a moment.
func (s *Session) Started() time.Time { return s.p.started }

// PID is the process ID of the session's Soloist, which the visualizer
// hears (#1635).
func (s *Session) PID() uint32 { return uint32(s.p.cmd.Process.Pid) }

// Release ends the need.
func (s *Session) Release() { s.once.Do(s.m.release) }

// Restart ends the session's Soloist, as it failed to play, whoever else
// needs it, and returns once it ended: the next Use starts it anew. One that
// took its place since stays. The session still ends with Release.
func (s *Session) Restart() {
	m := s.m
	m.mu.Lock()
	wait := func() {}
	if m.proc == s.p {
		wait = m.end(s.p)
	}
	m.mu.Unlock()
	wait()
}

// Played tells that a track played: the build is a good one, which a crash
// later doesn't change for the one before.
func (s *Session) Played() {
	m := s.m
	m.mu.Lock()
	defer m.mu.Unlock()
	st, err := m.kept()
	if err != nil || !st.Current.Built.Equal(s.p.build.Built) || st.Current.Played {
		return
	}
	if err := m.change(func(st *state) { st.Current.Played, st.Current.Failures = true, 0 }); err != nil {
		log.Printf("mixmusic: keeping that Spotify Soloist plays: %v", err)
	}
}

// release ends one use, and stops Soloist idleStop after the last: at
// once while it holds its device to itself, which MixMusic's own player
// may want next (#1635).
func (m *Manager) release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.uses--; m.uses > 0 || m.proc == nil {
		return
	}
	p := m.proc
	wait := idleStop
	if p.audio.Exclusive {
		wait = 0
	}
	m.idle = time.AfterFunc(wait, func() {
		m.mu.Lock()
		idle := m.uses == 0 && m.proc == p
		if idle {
			p.stopped = ErrStopped
		}
		m.mu.Unlock()
		if idle {
			proc.End(p.cmd.Process, stopPatience, p.ended)
		}
	})
}

// Stop ends Soloist at once, whoever needs it, one that starts too, and the
// downloads under way.
func (m *Manager) Stop() {
	m.installs.stop()
	m.stop()()
}

// stop has Soloist end, and one that starts, and returns what waits for it.
func (m *Manager) stop() (wait func()) {
	// Before it looks which one runs: one that starts looks the other way
	// around (startOnce), and one of the two sees the other.
	m.starts.stop()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.end(m.proc)
}

// end has p end, if it is one, and returns what waits for it. m.mu is held.
func (m *Manager) end(p *process) (wait func()) {
	if p == nil {
		return func() {}
	}
	p.stopped = ErrStopped
	return func() { proc.End(p.cmd.Process, stopPatience, p.ended) }
}

// NewKey tells that the listener's key is another one: a Soloist that runs
// with the last one ends, beside the caller, and the next starts with this.
func (m *Manager) NewKey() { go m.stop()() }

// Forget stops Soloist and removes the data it keeps: its own copy of the key,
// and its sign-in.
func (m *Manager) Forget() error {
	m.starting.takeFrom(&m.starts)
	defer m.starting.give()
	m.stop()()
	if err := patiently(func() error { return os.RemoveAll(m.data()) }); err != nil {
		return err
	}
	_, err := m.SawSignIn(false)
	return err
}

// start starts Soloist, and returns once it answers. m.starting is held.
func (m *Manager) start(ctx context.Context) (*process, error) {
	if _, err := m.archive(); err != nil {
		return nil, err
	}
	key, err := m.askKey(ctx)
	if err != nil {
		return nil, err
	}
	looked := false
	for tries := 1; ; tries++ {
		m.mu.Lock()
		st, err := m.kept()
		m.mu.Unlock()
		switch {
		case err != nil:
			return nil, err
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case !st.Current.here():
			return nil, ErrNotInstalled
		}
		var p *process
		if st.Current.expired() {
			err = ErrExpired
		} else {
			p, err = m.startOnce(ctx, st.Current, key)
		}
		var f failure
		switch {
		case err == nil:
			return p, nil
		case ctx.Err() != nil:
			return nil, err
		case errors.Is(err, ErrExpired) && !looked:
			looked = true
			if err := m.renew(ctx, st.Current); err != nil {
				return nil, fmt.Errorf("%w, and getting a newer one failed: %w", ErrExpired, err)
			}
		case errors.As(err, &f) && tries <= maxFailures && (f.crash || st.fallsBack()):
			// Again, or the build before (failed).
		default:
			return nil, err
		}
	}
}

// askKey returns the listener's key. The credential store may ask them before
// it gives it, for as long as they take, but ctx bounds the wait.
func (m *Manager) askKey(ctx context.Context) (string, error) {
	type answer struct {
		key string
		err error
	}
	got := make(chan answer, 1)
	go func() {
		key, err := m.Key()
		got <- answer{key, err}
	}()
	select {
	case a := <-got:
		return a.key, a.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// failure tells that a build of Soloist didn't run as it should.
type failure struct {
	// what it did, err how that went, and said the last it printed.
	what string
	err  error
	said string
	// crash tells that it ended by itself.
	crash bool
}

func (f failure) Error() string {
	s := "Spotify Soloist " + f.what
	if f.err != nil {
		s += " (" + f.err.Error() + ")"
	}
	if f.said != "" {
		s += ": " + f.said
	}
	return s
}

// fallsBack tells whether the build before takes over from one that fails too
// often: not if that one did as well.
func (st state) fallsBack() bool {
	return !st.Current.Played && st.Previous.here() && !st.Previous.expired() && st.Previous.Failures < maxFailures
}

// failed takes in that b failed as f tells: after maxFailures before a track
// played with it, the build before takes over. m.mu is held.
func (m *Manager) failed(b Build, f failure) {
	log.Printf("mixmusic: %v", f)
	st, err := m.kept()
	if err != nil || !st.Current.Built.Equal(b.Built) || st.Current.Played {
		return
	}
	if err := m.change(func(st *state) {
		st.Current.Failures++
		if st.Current.Failures >= maxFailures && st.fallsBack() {
			log.Printf("mixmusic: Spotify Soloist %s failed %d times: back to %s",
				st.Current.Version, st.Current.Failures, st.Previous.Version)
			st.Dropped = st.Current
			st.Current, st.Previous = st.Previous, Build{}
		}
	}); err != nil {
		log.Printf("mixmusic: keeping how Spotify Soloist failed: %v", err)
	}
}

// startOnce starts the build b with the key, and returns once it answers.
func (m *Manager) startOnce(ctx context.Context, b Build, key string) (*process, error) {
	fails := func(f failure) (*process, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.failed(b, f)
		return nil, f
	}
	path := m.path(b)
	if err := m.endLeftover(); err != nil {
		return nil, err
	}
	for _, dir := range []string{m.data(), m.Cache} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	// Left by one that ended by force: the new one's tell when it answers.
	port := filepath.Join(m.data(), "ws.port")
	if err := os.Remove(port); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := setKey(ctx, path, m.data(), key); err != nil {
		if f := (failure{}); errors.As(err, &f) {
			return fails(f)
		}
		return nil, err
	}

	said := &lastWords{hide: key}
	p := &process{build: b, ended: make(chan struct{}), started: time.Now(), audio: m.audio()}
	args := []string{"--device-name", m.Name, "--data-dir", m.data(), "--cache-dir", m.Cache,
		"--cache-size", strconv.Itoa(cacheMB), "--ws", "127.0.0.1:0"}
	if m.Audio != nil {
		args = append(args, p.audio.args()...)
	}
	p.cmd = proc.Command(context.Background(), path, args...)
	p.cmd.Stdout, p.cmd.Stderr = said, said
	done, err := proc.Tied(p.cmd)
	if err != nil {
		return fails(failure{what: "doesn't start", err: err})
	}
	m.mu.Lock()
	m.proc = p
	stopped := ctx.Err() // by stop, which didn't see p
	m.mu.Unlock()
	go func() {
		m.ended(p, <-done, said)
		close(p.ended)
	}()
	end := func() {
		m.mu.Lock()
		wait := m.end(p)
		m.mu.Unlock()
		wait()
	}
	if stopped != nil {
		end()
		return nil, stopped
	}

	timeout := time.NewTimer(startTimeout)
	defer timeout.Stop()
	look := time.NewTicker(20 * time.Millisecond)
	defer look.Stop()
	for {
		select {
		case <-p.ended:
			return nil, p.err
		case <-ctx.Done():
			end()
			return nil, ctx.Err()
		case <-timeout.C:
			end()
			if errors.As(p.err, new(failure)) {
				return nil, p.err // by itself just before, which ended counted
			}
			return fails(failure{what: "doesn't answer", said: said.String()})
		case <-look.C:
			if n, err := readNumber(port); err == nil && n > 0 {
				p.addr = net.JoinHostPort("127.0.0.1", strconv.Itoa(n))
				m.mu.Lock()
				p.answered = true
				m.mu.Unlock()
				return p, nil
			}
		}
	}
}

// errEnded tells that Soloist ended well, but not by MixMusic, as when the
// system asks every program to as it shuts down.
var errEnded = errors.New("Spotify Soloist ended")

// ended takes in that p ended, as err tells.
func (m *Manager) ended(p *process, err error, said *lastWords) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == p {
		m.proc = nil
	}
	var exit *exec.ExitError
	switch {
	case p.stopped != nil:
		p.err = p.stopped
	case errors.As(err, &exit) && exit.ExitCode() == exitExpired:
		p.err = ErrExpired
	case err == nil && p.answered:
		p.err = errEnded
	default:
		f := failure{what: "ended by itself", err: err, said: said.String(), crash: true}
		p.err = f
		m.failed(p.build, f)
	}
}

// setKey hands the listener's key to the Soloist at path, for its folder
// data, on its standard input: the computer's other users can read a command
// line.
func setKey(ctx context.Context, path, data, key string) error {
	if err := CheckKey(key); err != nil {
		return err
	}
	its, cancel := context.WithTimeout(ctx, keyTimeout)
	defer cancel()
	said := &lastWords{hide: key}
	cmd := proc.Command(its, path, "setup-api-key", "--data-dir", data)
	cmd.Stdin = strings.NewReader(key + "\n")
	cmd.Stdout, cmd.Stderr = said, said
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &exit) && exit.ExitCode() == exitExpired:
		return ErrExpired
	}
	return failure{what: "doesn't take the key", err: err, said: said.String()}
}

// endLeftover ends a Soloist of MixMusic's that a crash left running, which
// keeps its data folder to itself. Another program that got its number since
// is left alone.
func (m *Manager) endLeftover() error {
	pid, err := readNumber(filepath.Join(m.data(), "soloist.pid"))
	if err != nil || pid <= 0 {
		return nil
	}
	if !m.ours(pid) {
		return nil
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}
	defer p.Release()
	log.Printf("mixmusic: ending a Spotify Soloist left running")
	if err := p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("ending a Spotify Soloist left running: %w", err)
	}
	for range 100 {
		if !m.ours(pid) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.New("a Spotify Soloist left running doesn't end")
}

// ours tells whether the program numbered pid is one of the builds here.
func (m *Manager) ours(pid int) bool {
	path, err := programOf(pid)
	if err != nil {
		return false
	}
	runs, err := os.Stat(path)
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(m.builds())
	if err != nil {
		return false
	}
	for _, e := range entries {
		if here, err := os.Stat(filepath.Join(m.builds(), e.Name(), program())); err == nil && os.SameFile(runs, here) {
			return true
		}
	}
	return false
}

// readNumber reads the number the file at path holds.
func readNumber(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// lastWords keeps the last lines a program printed, without the key.
type lastWords struct {
	hide string

	mu   sync.Mutex
	text string
}

// maxWords bounds what lastWords keeps, more than a key.
const maxWords = 8 << 10

func (w *lastWords) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.text = strings.ReplaceAll(w.text+string(p), w.hide, "…")
	if n := len(w.text) - maxWords; n > 0 {
		w.text = w.text[n:]
	}
	return len(p), nil
}

// String returns the last five lines.
func (w *lastWords) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(w.text), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines[max(0, len(lines)-5):], "; ")
}
