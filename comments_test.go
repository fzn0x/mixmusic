package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeComments is YouTube's website as the comments' tests have it: the
// page of each video, by its ID, and the pages of comments, by their
// tokens. A token held waits until the test lets it go.
type fakeComments struct {
	mu    sync.Mutex
	pages map[string]youtube.VideoPage
	lists map[string]youtube.CommentsPage
	fail  map[string]error
	held  map[string]chan struct{}
	asked []string
}

// withComments has the comments and the likes answered by f, until the
// test ends.
func withComments(t *testing.T, f *fakeComments) *fakeComments {
	t.Helper()
	if f.fail == nil {
		f.fail = map[string]error{}
	}
	if f.held == nil {
		f.held = map[string]chan struct{}{}
	}
	wasPage, wasComments := videoPageOf, commentsOf
	videoPageOf = func(_ *shell, _ context.Context, video string) (youtube.VideoPage, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.asked = append(f.asked, "page:"+video)
		if err := f.fail["page:"+video]; err != nil {
			return youtube.VideoPage{}, err
		}
		if p, ok := f.pages[video]; ok {
			return p, nil
		}
		return youtube.VideoPage{}, youtube.ErrNotFound
	}
	commentsOf = func(_ *shell, ctx context.Context, video, token string) (youtube.CommentsPage, error) {
		f.mu.Lock()
		f.asked = append(f.asked, video+":"+token)
		held := f.held[token]
		f.mu.Unlock()
		if held != nil {
			select {
			case <-held:
			case <-ctx.Done():
				return youtube.CommentsPage{}, ctx.Err()
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if err := f.fail[token]; err != nil {
			return youtube.CommentsPage{}, err
		}
		if p, ok := f.lists[token]; ok {
			return p, nil
		}
		return youtube.CommentsPage{}, youtube.ErrNotFound
	}
	t.Cleanup(func() { videoPageOf, commentsOf = wasPage, wasComments })
	return f
}

// asks returns what f was asked, in turn.
func (f *fakeComments) asks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// fakeThreads are n comments, from the one numbered from on, by authors
// named after their numbers.
func fakeThreads(from, n int) []youtube.Comment {
	var out []youtube.Comment
	for i := from; i < from+n; i++ {
		text := fmt.Sprintf("Comment number %d", i)
		out = append(out, youtube.Comment{ID: fmt.Sprintf("c%d", i), Author: fmt.Sprintf("@fan%d", i), Published: "2 days ago",
			Ago: youtube.Age{N: 2, Unit: youtube.AgeDay}, Text: text, Parts: []media.TextRun{{Text: text}}})
	}
	return out
}

// sorts are the orders of the fake video's comments.
var fakeSorts = []youtube.CommentSort{{Title: "Top", Token: "top", Selected: true}, {Title: "Newest", Token: "newest"}}

// commentsShell is a window 1280 by 820 whose player plays track, of the
// video vid1 on YouTube, with f answering for its comments.
func commentsShell(t *testing.T, f *fakeComments, track media.Track) (*shell, *ui.Tester) {
	t.Helper()
	withComments(t, f)
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	return s, tester(t, s)
}

// commentsTrack is a YouTube Music track of the video vid1, 3:00 long.
var commentsTrack = media.Track{ID: "yt:vid1", Source: media.SourceYouTube, Title: "Paper Boats",
	Artists: []media.Ref{{Name: "The Shore"}}, DurationMs: 180000}

// TestCommentsPanel opens the comments from the player bar: nothing is
// asked until then. The panel shows their count and the sort switch,
// and each comment's author, age, text, likes and marks; their next page
// comes as the list nears its end, without the comments it repeats, and a
// page of none new ends the list. The button closes the panel again.
func TestCommentsPanel(t *testing.T) {
	first := fakeThreads(0, 20)
	first[0].Pinned, first[0].Creator, first[0].Verified, first[0].Hearted, first[0].Likes = true, true, true, true, 572000
	first[0].Edited = true
	second := append(fakeThreads(15, 10), fakeThreads(0, 1)...)
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Likes: 1234, Comments: "top"}},
		lists: map[string]youtube.CommentsPage{
			"top":   {Count: 2463240, Sorts: fakeSorts, Comments: first, Next: "page2"},
			"page2": {Count: -1, Comments: second, Next: "page3"},
			"page3": {Count: -1, Comments: fakeThreads(25, 5), Next: "page4"},
			// The fourth page repeats the third.
			"page4": {Count: -1, Comments: fakeThreads(25, 5), Next: "page5"},
		},
	}
	s, tt := commentsShell(t, f, commentsTrack)
	// Room for the comments' button in a Linux install's wider fonts too,
	// which have none to spare at 1280 points.
	tt.Resize(1600, 820)
	outputFrames(s, tt)
	if asked := f.asks(); len(asked) != 0 {
		t.Fatalf("asked %q before the comments opened", asked)
	}
	if a, ok := tt.AccessByRole(ui.RoleToggleButton, locales.CommentsTitle()); !ok || a.Checked {
		t.Errorf("the closed comments' button reads as on: %v (found %v)", a.Checked, ok)
	}
	click(t, s, tt, locales.CommentsTitle())
	if !turnedOn(tt, locales.CommentsTitle()) {
		t.Error("the open comments' button reads as off")
	}
	if s.panel.Peek() != panelComments || s.set.Panel != panelComments {
		t.Fatalf("the panel is %q, its setting %q", s.panel, s.set.Panel)
	}
	until(t, s, tt, "the comments", func() bool { return tt.HasText("Comment number 0") })
	if !hasAll(t, tt, "2,463,240 comments", s.lk.words(locales.CommentsTop()), s.lk.words(locales.CommentsNewest()), "@fan0", "2 days ago (edited)",
		locales.CommentsPinned(), "572K") {
		t.Fatalf("the panel shows %q", tt.Texts())
	}
	for _, label := range []string{locales.CommentsVerified(), locales.CommentsHearted(), locales.CommentsLikes(572000, "572K")} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("no %q", label)
		}
	}
	if got := f.asks(); !slices.Equal(got, []string{"page:vid1", "vid1:top"}) {
		t.Errorf("asked %q", got)
	}
	// Down the list: the next page comes, without the comments it repeats.
	var at ui.Point
	toEnd := func() {
		r, ok := tt.Find("Comment number 0")
		if ok {
			at = pt(r.X, r.Y+r.H/2)
		}
		tt.Scroll(at, 0, 1e5)
	}
	toEnd()
	until(t, s, tt, "the second page", func() bool { return len(s.commentsView.threads) == 25 })
	until(t, s, tt, "the third page", func() bool {
		toEnd()
		return len(s.commentsView.threads) == 30
	})
	ids := map[string]int{}
	for _, th := range s.commentsView.threads {
		ids[th.c.ID]++
	}
	if len(ids) != 30 {
		t.Errorf("%d comments, %d of them apart", len(s.commentsView.threads), len(ids))
	}
	// The fourth page repeats the third: nothing new ends the list.
	until(t, s, tt, "the end of the list", func() bool {
		toEnd()
		return slices.Contains(f.asks(), "vid1:page4") && !s.commentsView.asking
	})
	for range 5 {
		toEnd()
		drain(s)
		tt.Frame()
	}
	if slices.Contains(f.asks(), "vid1:page5") || s.commentsView.next != "" {
		t.Errorf("a page of nothing new didn't end the list: asked %q", f.asks())
	}
	click(t, s, tt, locales.CommentsTitle())
	if s.panel.Peek() != "" {
		t.Errorf("the button left the panel %q", s.panel)
	}
}

// TestCommentsSort shows the newest comments first with the switch, from
// the token of YouTube's sort menu, and the top ones again.
func TestCommentsSort(t *testing.T) {
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{
			"top":    {Count: 40, Sorts: fakeSorts, Comments: fakeThreads(0, 3)},
			"newest": {Count: 40, Sorts: []youtube.CommentSort{{Title: "Top", Token: "top"}, {Title: "Newest", Token: "newest", Selected: true}}, Comments: fakeThreads(100, 3)},
		},
	}
	s, tt := commentsShell(t, f, commentsTrack)
	s.showPanel(panelComments)
	until(t, s, tt, "the top comments", func() bool { return tt.HasText("Comment number 0") })
	click(t, s, tt, s.lk.words(locales.CommentsNewest()))
	until(t, s, tt, "the newest comments", func() bool { return tt.HasText("Comment number 100") })
	if tt.HasText("Comment number 0") || s.commentsView.sort != 1 {
		t.Errorf("the newest first shows %q", tt.Texts())
	}
	click(t, s, tt, s.lk.words(locales.CommentsTop()))
	until(t, s, tt, "the top comments again", func() bool { return tt.HasText("Comment number 0") })
	if got := f.asks(); !slices.Equal(got, []string{"page:vid1", "vid1:top", "vid1:newest", "vid1:top"}) {
		t.Errorf("asked %q", got)
	}
}

// TestCommentsReplies opens a comment's replies under it, without the
// ones a later page repeats, and their next page with Show more replies;
// a second click hides them.
func TestCommentsReplies(t *testing.T) {
	threads := fakeThreads(0, 2)
	threads[0].Replies, threads[0].RepliesToken = 3, "replies"
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{
			"top":      {Count: 5, Comments: threads},
			"replies":  {Count: -1, Comments: fakeThreads(50, 2), Next: "replies2"},
			"replies2": {Count: -1, Comments: append(fakeThreads(51, 1), fakeThreads(52, 1)...)},
		},
	}
	s, tt := commentsShell(t, f, commentsTrack)
	s.showPanel(panelComments)
	until(t, s, tt, "the comments", func() bool { return tt.HasText("Comment number 1") })
	click(t, s, tt, locales.CommentsReplies(3, "3"))
	until(t, s, tt, "the replies", func() bool { return tt.HasText("Comment number 51") })
	click(t, s, tt, locales.CommentsMoreReplies())
	until(t, s, tt, "more replies", func() bool { return tt.HasText("Comment number 52") })
	if th := s.commentsView.threads[0]; len(th.replies) != 3 || th.next != "" {
		t.Errorf("replies %+v, next %q", th.replies, th.next)
	}
	if tt.HasText(locales.CommentsMoreReplies()) {
		t.Error("Show more replies after the last page")
	}
	click(t, s, tt, locales.CommentsHideReplies())
	if tt.HasText("Comment number 50") || s.commentsView.threads[0].open {
		t.Errorf("hidden, the replies show: %q", tt.Texts())
	}
	if got := f.asks(); !slices.Equal(got, []string{"page:vid1", "vid1:top", "vid1:replies", "vid1:replies2"}) {
		t.Errorf("asked %q", got)
	}
}

// TestCommentsFollowTheTrack shows the comments of the track that plays:
// a page that comes late, for the track before, never shows under the
// next one's.
func TestCommentsFollowTheTrack(t *testing.T) {
	other := media.Track{ID: "yt:vid2", Source: media.SourceYouTube, Title: "Low Water", DurationMs: 200000}
	late := make(chan struct{})
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Comments: "top1"}, "vid2": {VideoID: "vid2", Comments: "top2"}},
		lists: map[string]youtube.CommentsPage{
			"top1": {Count: 1, Comments: fakeThreads(0, 1)},
			"top2": {Count: 1, Comments: fakeThreads(200, 1)},
		},
		held: map[string]chan struct{}{"top1": late},
	}
	withComments(t, f)
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{commentsTrack, other}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	s.showPanel(panelComments)
	until(t, s, tt, "the first page asked", func() bool { return slices.Contains(f.asks(), "vid1:top1") })
	s.p.Next()
	s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.ID == other.ID })
	until(t, s, tt, "the next track's comments", func() bool { return tt.HasText("Comment number 200") })
	// The late page comes, and goes.
	close(late)
	time.Sleep(100 * time.Millisecond)
	drain(s)
	tt.Frame()
	if tt.HasText("Comment number 0") || len(s.commentsView.threads) != 1 {
		t.Errorf("the late page showed under the next track's: %q", tt.Texts())
	}
}

// TestCommentsStates tells why there are no comments: nothing plays, a
// file on this computer has none, a Spotify track waits for its
// recording, the comments are turned off or none were written, and why
// a page failed, with Try again.
func TestCommentsStates(t *testing.T) {
	f := withComments(t, &fakeComments{
		pages: map[string]youtube.VideoPage{
			"off": {VideoID: "off", CommentsOff: true, Likes: 3},
			"new": {VideoID: "new", Comments: "none"},
			"bad": {VideoID: "bad", Comments: "fails"},
		},
		lists: map[string]youtube.CommentsPage{"none": {Count: 0}, "fails": {Count: 2, Comments: fakeThreads(0, 2)}},
		fail:  map[string]error{"fails": errors.New("youtube music: HTTP 500")},
	})
	s := newTestShell(t)
	tt := tester(t, s)
	s.showPanel(panelComments)
	redraw(s)
	if !tt.HasText(locales.CommentsPlayToSee()) {
		t.Errorf("nothing plays: %q", tt.Texts())
	}
	for _, tc := range []struct {
		track media.Track
		want  string
	}{
		{media.Track{ID: media.ID(media.SourceFile, "C:/Music/a.flac"), Source: media.SourceFile, Title: "A"}, locales.CommentsNotOnYouTube()},
		{media.Track{ID: "spotify:x", Source: media.SourceSpotify, Title: "B"}, locales.CommentsWaitRecording()},
		{media.Track{ID: "yt:off", Source: media.SourceYouTube, Title: "C"}, locales.CommentsOff()},
		{media.Track{ID: "yt:new", Source: media.SourceYouTube, Title: "D"}, locales.CommentsNoneYet()},
		{media.Track{ID: "yt:bad", Source: media.SourceYouTube, Title: "E"}, "youtube music: HTTP 500"},
	} {
		s.p.PlayTracks([]media.Track{tc.track}, 0)
		s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.ID == tc.track.ID })
		until(t, s, tt, tc.want, func() bool { return tt.HasText(tc.want) })
	}
	f.mu.Lock()
	delete(f.fail, "fails")
	f.mu.Unlock()
	click(t, s, tt, locales.WidgetsTryAgain())
	until(t, s, tt, "the comments after Try again", func() bool { return tt.HasText("Comment number 1") })
	if asked := f.asks(); slices.Contains(asked, "page:"+media.ID(media.SourceFile, "C:/Music/a.flac")) || len(asked) != 6 {
		t.Errorf("asked %q", asked)
	}
}

// TestCommentText shows a comment's words as they are, never as markup:
// its links open in the browser, its times within the track play it from
// there, and a time past its end is words. A long comment folds, until
// Read more.
func TestCommentText(t *testing.T) {
	long := ""
	for i := range 12 {
		long += fmt.Sprintf("line %d of a long story\n", i)
	}
	threads := []youtube.Comment{
		{ID: "a", Author: "@a", Text: "<b>not bold</b> at 1:05, or 9:00, see example.com", Parts: []media.TextRun{
			{Text: "<b>not bold</b> at "}, {Text: "1:05", Seek: true, AtMs: 65000}, {Text: ", or "},
			{Text: "9:00", Seek: true, AtMs: 540000}, {Text: ", see "}, {Text: "example.com", Link: "https://example.com/"}}},
		{ID: "b", Author: "@b", Text: long, Parts: []media.TextRun{{Text: long}}},
	}
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{"top": {Count: 2, Comments: threads}},
	}
	s, tt := commentsShell(t, f, commentsTrack)
	var opened []string
	was := openWebPage
	openWebPage = func(_ *shell, u string) { opened = append(opened, u) }
	t.Cleanup(func() { openWebPage = was })
	s.showPanel(panelComments)
	until(t, s, tt, "the comments", func() bool { return tt.HasText("<b>not bold</b> at ") })
	click(t, s, tt, "example.com")
	if !slices.Equal(opened, []string{"https://example.com/"}) {
		t.Errorf("opened %q", opened)
	}
	click(t, s, tt, locales.EpisodePlayFrom("1:05"))
	s.settle(t, func(st player.State) bool { return st.Position >= 65*time.Second })
	if _, ok := tt.Find(locales.EpisodePlayFrom("9:00")); ok {
		t.Error("a time past the track's end plays it")
	}
	if !tt.HasText(locales.CommentsReadMore()) {
		t.Fatalf("a long comment has no Read more: %q", tt.Texts())
	}
	click(t, s, tt, locales.CommentsReadMore())
	if !s.commentsView.whole["b"] || !tt.HasText(locales.CommentsShowLess()) {
		t.Errorf("Read more left it folded: %q", tt.Texts())
	}
}

// TestCommentsOfASpotifyTrack shows a Spotify track's comments once its
// recording on YouTube Music is found: that recording's.
func TestCommentsOfASpotifyTrack(t *testing.T) {
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"rec1": {VideoID: "rec1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{"top": {Count: 1, Comments: fakeThreads(7, 1)}},
	}
	spotify := media.Track{ID: "spotify:sp1", Source: media.SourceSpotify, Title: "Teardrop", DurationMs: 300000}
	withComments(t, f)
	// The recording found for it before, as matches.json keeps it.
	s := newTestShellOf(t, func(o *app.Options) {
		found := `{"spotify:sp1": {"id": "yt:rec1", "source": "youtube", "title": "Teardrop"}}`
		if err := os.WriteFile(filepath.Join(o.CacheDir, "matches.json"), []byte(found), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	s.p.PlayTracks([]media.Track{spotify}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	s.showPanel(panelComments)
	until(t, s, tt, "the recording's comments", func() bool { return tt.HasText("Comment number 7") })
}

// TestCommentsCommand shows and hides the comments from the palette.
func TestCommentsCommand(t *testing.T) {
	f := &fakeComments{pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", CommentsOff: true}}}
	s, tt := commentsShell(t, f, commentsTrack)
	runCommand(t, s, tt, "view.comments")
	until(t, s, tt, "the comments", func() bool { return tt.HasText(locales.CommentsOff()) })
	if s.panel.Peek() != panelComments {
		t.Fatalf("the command showed %q", s.panel)
	}
	runCommand(t, s, tt, "view.comments")
	if s.panel.Peek() != "" {
		t.Errorf("the command left %q", s.panel)
	}
}

// TestCommentsInTheSheet shows the comments as the now playing sheet's
// fourth page on a phone, by its chip, and in a tablet's two panes, whose
// player bar has no room for their button, by the palette's command.
func TestCommentsInTheSheet(t *testing.T) {
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"1": {VideoID: "1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{"top": {Count: 1, Comments: fakeThreads(3, 1)}},
	}
	withComments(t, f)
	s, tt := sheetShell(t)
	tapOn(t, s, tt, s.lk.words(locales.CommentsTitle()))
	settle(tt)
	until(t, s, tt, "the sheet's comments", func() bool { return tt.HasText("Comment number 3") })
	if s.phone.pages.Peek() != sheetComments {
		t.Errorf("the chip showed page %d", s.phone.pages.Peek())
	}
	accessible(t, "the sheet's comments", tt)

	two := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0]}})
	tt2 := testerOf(t, two, 800, 1000)
	runCommand(t, two, tt2, "view.comments")
	settle(tt2)
	if !two.phone.sheet.Peek() || two.phone.pages.Peek() != sheetComments {
		t.Errorf("two panes: the sheet %v at page %d", two.phone.sheet.Peek(), two.phone.pages.Peek())
	}
}

// TestCommentsHidden leaves the comments out of Now playing on a phone and a
// tablet whose user hid them in the settings, and asks YouTube for none
// (#1589). A computer, which arranges its player bar, isn't asked.
func TestCommentsHidden(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	f := withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{"1": {VideoID: "1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{"top": {Count: 1, Comments: fakeThreads(1, 1)}}})
	command := func(s *shell) bool {
		return slices.ContainsFunc(s.commands(), func(c command) bool { return c.id == "view.comments" })
	}
	hide := func(s *shell, tt *ui.Tester) {
		t.Helper()
		show(s, tt, "/settings/playback")
		reveal(tt, locales.CommentsHideTitle())
		clickRole(t, s, tt, ui.RoleSwitch, locales.CommentsHideTitle())
		settle(tt)
		if !s.svc.Preferences.Get().HideComments {
			t.Fatal("the switch isn't kept")
		}
	}

	s, tt := sheetShell(t)
	title := s.lk.words(locales.CommentsTitle())
	if !tt.HasText(title) || !command(s) {
		t.Error("the comments are hidden at first")
	}
	s.phone.sheetSig().Set(false)
	settle(tt)
	hide(s, tt)
	show(s, tt, "/")
	s.openNowSheet()
	settle(tt)
	if tt.HasText(title) || command(s) {
		t.Errorf("the comments' tab shows: %v, their command: %v", tt.HasText(title), command(s))
	}
	// The queue is the last page: a swipe on goes nowhere.
	s.phone.pageSig().Set(sheetQueue)
	settle(tt)
	tt.FingerDown(pt(350, 500))
	for x := float32(330); x >= 30; x -= 20 {
		tt.FingerMove(pt(x, 500))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(30, 500))
	settle(tt)
	if got := s.phone.pages.Peek(); got != sheetQueue {
		t.Errorf("a swipe on from the queue shows page %d", got)
	}
	if got := f.asks(); len(got) != 0 {
		t.Errorf("YouTube is asked for %q", got)
	}

	// A tablet on its side, whose side panel shows them, closes it.
	s, tt = commentsShell(t, f, commentsTrack)
	tt.Resize(1600, 900)
	settle(tt)
	s.showPanel(panelComments)
	settle(tt)
	hide(s, tt)
	if got := s.panel.Peek(); got != "" {
		t.Errorf("the side panel still shows %q", got)
	}
	if _, ok := tt.Find(locales.CommentsTitle()); ok || slices.Contains(s.barShown(), barComments) {
		t.Error("the player bar shows the comments' button")
	}
	if slices.ContainsFunc(s.barParts(), func(p windowPart) bool { return p.key == barComments }) {
		t.Error("the player bar's editor lists the comments")
	}

	onPhone = false
	if s.hidesComments() || !command(s) {
		t.Error("a computer hides the comments for a phone's setting")
	}
}

// TestCommentsHiddenAtStart starts a tablet that hides the comments with no
// side panel where its settings, of a computer's backup, open them there,
// and asks YouTube for none. A TV has no switch for them, and shows them.
func TestCommentsHiddenAtStart(t *testing.T) {
	defer func(was bool, tv func() bool) { onPhone, television = was, tv }(onPhone, television)
	onPhone = true
	f := withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Comments: "top"}}})
	start := func() *shell {
		t.Helper()
		return newTestShellWith(t, func(o *app.Options) {
			if err := os.WriteFile(filepath.Join(o.DataDir, "settings.json"), []byte(`{"layout": "tiles", "panel": "comments", "hideComments": true}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: []media.Track{commentsTrack}})
	}
	s := start()
	tt := testerOf(t, s, 1280, 800)
	settle(tt)
	if got := s.panel.Peek(); got != "" || !s.set.HideComments {
		t.Errorf("the tablet starts with the side panel %q, hiding them: %v", got, s.set.HideComments)
	}
	if got := f.asks(); len(got) != 0 {
		t.Errorf("YouTube is asked for %q", got)
	}
	television = func() bool { return true }
	if s = start(); s.panel.Peek() != panelComments {
		t.Errorf("a TV starts with the side panel %q", s.panel.Peek())
	}
}

// TestCommentsRefresh reads the comments again with the page, as F5
// refreshes it.
func TestCommentsRefresh(t *testing.T) {
	f := &fakeComments{
		pages: map[string]youtube.VideoPage{"vid1": {VideoID: "vid1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{"top": {Count: 1, Comments: fakeThreads(0, 1)}},
	}
	s, tt := commentsShell(t, f, commentsTrack)
	s.showPanel(panelComments)
	until(t, s, tt, "the comments", func() bool { return tt.HasText("Comment number 0") })
	f.mu.Lock()
	f.lists["top"] = youtube.CommentsPage{Count: 2, Comments: fakeThreads(0, 2)}
	f.mu.Unlock()
	s.refreshPage()
	until(t, s, tt, "the comments again", func() bool { return tt.HasText("Comment number 1") })
	if got := f.asks(); !slices.Equal(got, []string{"page:vid1", "vid1:top", "page:vid1", "vid1:top"}) {
		t.Errorf("asked %q", got)
	}
}

// TestCommentsButtonGivesWay gives the device button the room of a player
// bar 1280 wide, which has room for it alone, and the comments' button the
// moon's: a wider bar shows all three. While the comments show, their
// button does too, to hide them.
func TestCommentsButtonGivesWay(t *testing.T) {
	withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{}})
	s := outputShell(t, func() []app.OutputDevice {
		return []app.OutputDevice{{ID: "sp", Name: "Speakers"}, {ID: "hp", Name: "Headphones"}}
	})
	tt := testerOf(t, s, 1280, 820)
	settleOutput(t, s, tt)
	_, device := tt.Find("Output device: System default")
	_, comments := tt.Find(locales.CommentsTitle())
	if !device || comments || sleepLabel(tt) != "" {
		t.Errorf("1280 wide: the device button %v, the comments' %v, the moon %q", device, comments, sleepLabel(tt))
	}
	runCommand(t, s, tt, "view.comments")
	outputFrames(s, tt)
	if b, ok := tt.Find(locales.CommentsTitle()); !ok || b.X+b.W > 1280 {
		t.Errorf("the comments show, their button at %v, %v", b, ok)
	}
	runCommand(t, s, tt, "view.comments")
	tt.Resize(1600, 820)
	settleOutput(t, s, tt)
	outputFrames(s, tt)
	_, device = tt.Find("Output device: System default")
	_, comments = tt.Find(locales.CommentsTitle())
	if !device || !comments || sleepLabel(tt) == "" {
		t.Errorf("1600 wide: the device button %v, the comments' %v, the moon %q", device, comments, sleepLabel(tt))
	}
	for _, label := range []string{"Volume", "Open the mini player"} {
		if r, ok := tt.Find(label); !ok || r.X+r.W > 1600 {
			t.Errorf("%q is at %v, out of the window", label, r)
		}
	}
}

// TestPlayerBarSharesItsRoom gives the comments', the device's and the sleep
// timer's buttons their room in either order the user may have them in
// (#588): the device's comes as the devices are found in the frame the
// comments' button shows, before the bar measures its room with it, and as
// it takes the place of another as wide. Then they stay, and the window asks
// for no more frames.
func TestPlayerBarSharesItsRoom(t *testing.T) {
	withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{}})
	all := []app.OutputDevice{{ID: "sp", Name: "Speakers"}, {ID: "hp", Name: "Headphones"}}
	device, comments, moon := "the device's", "the comments'", "the moon"
	for name, bar := range map[string][]settings.Arranged{
		"as made":      nil,
		"device first": {{Key: barOutput}, {Key: barComments}},
	} {
		for _, c := range []struct {
			what string
			w    float32
			hide string
			// late has the second device come once the window is made.
			late bool
			want []string
		}{
			{"narrow", 1280, "", false, []string{device}},
			{"narrow, a device found late", 1280, "", true, []string{device}},
			{"a little wider, a device found late", 1340, "", true, []string{device}},
			{"wide, a device found late", 1600, "", true, []string{device, comments, moon}},
			{"wide with no moon, a device found late", 1600, barSleep, true, []string{device, comments}},
		} {
			t.Run(name+"/"+c.what, func(t *testing.T) {
				s := outputShell(t, func() []app.OutputDevice { return all })
				st := s.svc.Preferences.Get()
				st.PlayerBar = slices.Clone(bar)
				if c.hide != "" {
					st.PlayerBar = append(st.PlayerBar, settings.Arranged{Key: c.hide, Hidden: true})
				}
				if _, err := s.svc.Preferences.Set(st); err != nil {
					t.Fatal(err)
				}
				s.refresh()
				l := &loaded[[]app.OutputDevice]{done: true, value: all}
				if c.late {
					l.value = all[:1]
				}
				s.loads[outputDevicesKey] = l
				// No frame yet: the devices come before the room is measured
				// with the comments' button. With no moon, they come once it
				// is, and the device's button leaves the room as it was.
				tt := newTester(t, s, s.view, c.w, 820)
				if c.hide != "" {
					settle(tt)
				}
				l.value = all
				l.changed()
				settle(tt)
				for i := range 6 {
					tt.Frame()
					var got []string
					if _, ok := tt.Find("Output device: System default"); ok {
						got = append(got, device)
					}
					if _, ok := tt.Find(locales.CommentsTitle()); ok {
						got = append(got, comments)
					}
					if sleepLabel(tt) != "" {
						got = append(got, moon)
					}
					if !slices.Equal(got, c.want) {
						t.Fatalf("frame %d: the bar shows the buttons %q, want %q", i, got, c.want)
					}
				}
				if tt.FrameRequested() {
					t.Error("the window asks for frames once the buttons showed")
				}
			})
		}
	}
}
