package soloist

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
	"github.com/fzn0x/mixmusic/internal/tools"
)

// buildsURL is where Spotify has its builds: their addresses stay the same
// from one build to the next. It is a variable for tests.
var buildsURL = "https://soloist-builds.spotifycdn.com/"

const (
	// downloadTimeout is how long a download may take: 10 to 15 MB, over a
	// slow connection too.
	downloadTimeout = 30 * time.Minute
	// versionTimeout is how long the first run of a build may: macOS asks
	// Apple about a program then.
	versionTimeout = 2 * time.Minute
)

// Install downloads Spotify's build for this computer, checks that it is
// Spotify's and that it runs, and puts it in place of the one here. A
// Soloist that runs goes on, and the next one to start is the new one.
func (m *Manager) Install(ctx context.Context, progress tools.Progress) (err error) {
	ctx, done := m.installs.under(ctx)
	defer done(&err)
	if err := m.installing.take(ctx); err != nil {
		return err
	}
	defer m.installing.give()
	return m.install(ctx, progress, false)
}

// renew installs the newest build in place of b, which is past its days, unless
// an update did while it waited. m.starting is held.
func (m *Manager) renew(ctx context.Context, b Build) error {
	if err := m.installing.take(ctx); err != nil {
		return err
	}
	defer m.installing.give()
	m.mu.Lock()
	st, err := m.kept()
	m.mu.Unlock()
	if err != nil || !st.Current.Built.Equal(b.Built) {
		return err
	}
	return m.install(ctx, nil, false)
}

// install installs as Install does, or, for an update, only a build newer than
// the one here that wasn't dropped. m.installing is held.
func (m *Manager) install(ctx context.Context, progress tools.Progress, update bool) error {
	name, err := m.archive()
	if err != nil {
		return err
	}
	data, header, err := tools.Download(ctx, m.client(), buildsURL+name, progress)
	if err != nil {
		return fmt.Errorf("downloading Spotify Soloist: %w", err)
	}
	if err := os.MkdirAll(m.builds(), 0o700); err != nil {
		return err
	}
	m.sweep()
	tmp, err := os.MkdirTemp(m.builds(), ".new-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := unpack(name, data, tmp); err != nil {
		return fmt.Errorf("unpacking Spotify Soloist: %w", err)
	}
	if err := verify(ctx, filepath.Join(tmp, program())); err != nil {
		return err
	}
	b, err := buildOf(ctx, filepath.Join(tmp, program()))
	if err != nil {
		return err
	}
	b.Tag = header.Get("ETag")
	m.mu.Lock()
	st, err := m.kept()
	if err == nil && update && (!b.Built.After(st.Current.Built) || b.Built.Equal(st.Dropped.Built)) {
		defer m.mu.Unlock()
		return m.change(func(st *state) { st.Passed = b.Tag })
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}
	if b.expired() {
		return ErrExpired
	}

	// One of the same build may run: it stays, and only its tag may be new.
	if dst := m.path(b); !isFile(dst) {
		dst = filepath.Dir(dst)
		if err := patiently(func() error { return errors.Join(os.RemoveAll(dst), os.Rename(tmp, dst)) }); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.change(func(st *state) {
		if st.Current.Built.Equal(b.Built) {
			st.Current.Tag = b.Tag
			return
		}
		// The build before is one that played, if any did.
		if st.Current.Played || !st.Previous.here() || st.Previous.Built.Equal(b.Built) {
			st.Previous = st.Current
		}
		st.Current = b
	})
}

// client returns the client of the downloads, over HTTPS alone: Spotify signs
// no build for Linux, where this is all that tells that one is its own.
func (m *Manager) client() *http.Client {
	c := *m.HTTP
	c.Timeout = downloadTimeout
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("%s leads to %s without HTTPS", via[0].URL.Host, req.URL.Host)
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	return &c
}

// sweep removes the builds that are neither kept nor running, and what an
// install that didn't end left. An install does it first, not last: the
// build it changes may be about to start. m.installing is held.
func (m *Manager) sweep() {
	m.mu.Lock()
	st, err := m.kept()
	keep := map[string]bool{st.Current.folder(): true, st.Previous.folder(): true}
	if m.proc != nil {
		keep[m.proc.build.folder()] = true
	}
	m.mu.Unlock()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(m.builds())
	if err != nil {
		return
	}
	for _, e := range entries {
		if keep[e.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(m.builds(), e.Name())); err != nil {
			log.Printf("mixmusic: removing an old Spotify Soloist: %v", err)
		}
	}
}

// versionLine is what soloist --version prints, with the time of the build in
// Unix seconds:
//
//	soloist 2.1.1.14 build 1798178463 (20261225) (gf827bc67b2) (windows/x86_64)
var versionLine = regexp.MustCompile(`^soloist (\S+) build (\d+)\b`)

// buildOf asks the program at path which build it is, which tells that it runs
// here too.
func buildOf(ctx context.Context, path string) (Build, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	var out []byte
	if err := patiently(func() (err error) {
		out, err = proc.Command(ctx, path, "--version").Output()
		return err
	}); err != nil {
		return Build{}, fmt.Errorf("Spotify Soloist doesn't start here: %w", err)
	}
	parts := versionLine.FindSubmatch(out)
	if parts == nil {
		return Build{}, fmt.Errorf("Spotify Soloist tells no version: %.80q", out)
	}
	built, err := strconv.ParseInt(string(parts[2]), 10, 64)
	if err != nil {
		return Build{}, err
	}
	return Build{Version: string(parts[1]), Built: time.Unix(built, 0).UTC()}, nil
}

// How often Update looks for a newer build: more often in the last days of
// the one here.
const (
	lookEvery     = 7 * 24 * time.Hour
	lastDays      = 30 * 24 * time.Hour
	lookLastEvery = 24 * time.Hour
)

// due tells whether it is time to look for a newer build than st's.
func (st state) due() bool {
	every := lookEvery
	if st.Failed || now().Add(lastDays).After(st.Current.Expires()) {
		every = lookLastEvery
	}
	since := now().Sub(st.Checked)
	// A clock set back would keep it from looking for as long.
	return since >= every || since < 0
}

// Update installs a newer build than the one here, if Spotify has one: it
// asks once a week, and once a day in the last 30 days of this one and after a
// download that failed, and answers false at once in between. One that failed
// to start too often isn't installed again.
func (m *Manager) Update(ctx context.Context) (updated bool, err error) {
	name, err := m.archive()
	if err != nil {
		return false, nil
	}
	ctx, done := m.installs.under(ctx)
	defer done(&err)
	if err := m.installing.take(ctx); err != nil {
		return false, err
	}
	defer m.installing.give()
	m.mu.Lock()
	before, err := m.kept()
	m.mu.Unlock()
	if err != nil || !before.Current.here() || !before.due() {
		return false, err
	}
	tag, err := m.latestTag(ctx, name)
	if err != nil {
		return false, fmt.Errorf("looking for a newer Spotify Soloist: %w", err)
	}
	known := tag != "" && (tag == before.Current.Tag || tag == before.Dropped.Tag || tag == before.Passed)
	m.mu.Lock()
	// Failed until it's here, should MixMusic quit meanwhile.
	err = m.change(func(st *state) { st.Checked, st.Failed = now(), !known })
	m.mu.Unlock()
	if err != nil || known {
		return false, err
	}
	if err := m.install(ctx, nil, true); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	err = m.change(func(st *state) {
		st.Failed = false
		updated = !st.Current.Built.Equal(before.Current.Built)
	})
	return updated, err
}

// latestTag returns the ETag of Spotify's build for this system, which its
// server tells without the download.
func (m *Manager) latestTag(ctx context.Context, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, buildsURL+name, nil)
	if err != nil {
		return "", err
	}
	res, err := m.client().Do(req)
	if err != nil {
		return "", err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return res.Header.Get("ETag"), nil
}
