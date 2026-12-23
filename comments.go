package main

// The comments of the track that plays (#585): the third side panel,
// beside the lyrics and Up next, which the player bar's Comments button
// and the palette's "Show or hide the comments" open, and the now playing
// sheet's fourth page on a phone and in a tablet's two panes. They are
// YouTube's, of the track's video or of the YouTube Music recording that
// plays for a Spotify track, read signed out (internal/app's comments.go):
// MixMusic reads them, and writes none. Nothing is asked until they show.
// Their pages load as the list nears its end, a thread's replies under it
// as they open, and the list builds only the rows near the view.

import (
	"context"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// commentsNear is how near the end of the comments read the last row
// shown comes, in rows, before the next page is asked for.
const commentsNear = 4

// videoPageOf reads the page of video on YouTube's website, with its likes
// and the token of its comments; tests replace it.
var videoPageOf = func(s *shell, ctx context.Context, video string) (youtube.VideoPage, error) {
	return s.svc.Catalog.VideoPage(ctx, video)
}

// commentsOf reads the page of the comments, or of replies, of video at
// token; tests replace it.
var commentsOf = func(s *shell, ctx context.Context, video, token string) (youtube.CommentsPage, error) {
	return s.svc.Catalog.Comments(ctx, video, token)
}

// videoPageKey is what fetch keeps the page of video by, which the
// comments and Track info's likes share.
func videoPageKey(video string) string { return "video-page:" + video }

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// commentsView is what the comments keep from frame to frame: the video
// they're of, in which order, what was read of them, and where the list
// is.
type commentsView struct {
	// video is the video whose comments show, and sort their order, 0 for
	// Top and 1 for Newest.
	video string
	sort  int
	// gen counts the lists started: a page that comes for one before, as
	// for the track before, is dropped.
	gen int
	// count is how many comments the video has, -1 until a page tells;
	// sorts are the orders YouTube's menu offers, with their first pages'
	// tokens.
	count int64
	sorts []youtube.CommentSort
	// threads are the comments read, in their order, and seen their IDs,
	// which drop a comment a later page repeats.
	threads []*commentThread
	seen    map[string]bool
	// started is set once the first page was asked for, and read once it
	// came; next is the token of the next page, "" after the last; asking
	// is set while a page is asked for, and failed is why the last one
	// failed, until Try again.
	started, read bool
	next          string
	asking        bool
	failed        error
	// whole holds the comments whose long text shows whole, by their IDs.
	whole map[string]bool
	list  ui.ListState
	// answers counts the answers of the video's page the comments read:
	// a new one, as a refresh brings, reads them again.
	answers int
}

// commentThread is a comment, and its replies once they open.
type commentThread struct {
	c youtube.Comment
	// open is set while its replies show. The rest is the list's, for the
	// replies: those read, their IDs, the token of their next page, and
	// whether the first was asked for, one is asked for, or one failed.
	open    bool
	replies []youtube.Comment
	seen    map[string]bool
	next    string
	started bool
	asking  bool
	failed  error
}

// reset starts the comments of video afresh, in the order sort: what
// comes for those before is dropped. The orders YouTube offers, and the
// comments shown whole, stay with their video.
func (v *commentsView) reset(video string, sort int) {
	sorts, whole := v.sorts, v.whole
	if video != v.video || whole == nil {
		sorts, whole = nil, map[string]bool{}
	}
	*v = commentsView{video: video, sort: sort, gen: v.gen + 1, count: -1, sorts: sorts, seen: map[string]bool{}, whole: whole}
}

// roomComments is the width the comments' button needs beside the others
// in the player bar, with its gap.
const roomComments = 36

// commentsButton shows and hides the comments, beside the lyrics' and the
// queue's buttons, where the player bar has room for it. It gives way to
// the device button, which a narrow window has room for alone, and the moon
// to it (sleeptimer.go): it shows once there is room for it and a little
// more, and while it showed, until none is left; never while the device
// button waits for room; and always while the comments show, to hide them.
// The palette's command shows them whatever the room, and in two panes the
// now playing sheet's chip does too.
func (s *shell) commentsButton(room *outputSlot) {
	open, was := s.panelOpen(panelComments), room.comments
	waits := s.outputChoice() && !room.shown
	switch {
	case open:
		room.comments = true
	case was:
		room.comments = !waits && room.free >= 1
	default:
		room.comments = !waits && room.free >= roomComments+4
	}
	room.commentsWait = !room.comments
	if room.comments && !was {
		// It comes in this frame, which the room measured knows nothing
		// of yet: it takes its room from what the buttons after it have.
		room.free -= roomComments
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !room.comments {
		// Without the gap before it.
		ui.Row().Key("comments-slot").Style(style.NoShrink(true), style.MarginEnd(-4))
		return
	}
	s.iconButton("comments", "comments", locales.CommentsTitle(), open, 18).OnClick(func() {
		s.togglePanel(panelComments)
	})
}

// commentsPanel is the side panel of the comments.
func (s *shell) commentsPanel() {
	s.panelHead(locales.CommentsTitle(), nil)
	s.comments("panel")
}

// sheetCommentsPage is the now playing sheet's page of the comments.
func (s *shell) sheetCommentsPage() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { s.comments("sheet") })
}

// comments shows the comments of the track that plays, where says in
// which view: "panel" or "sheet".
func (s *shell) comments(where string) {
	v := &s.commentsView
	cur, ok := s.st.Current()
	if !ok {
		s.emptyIn(locales.CommentsPlayToSee())
		return
	}
	t := cur.Track
	video := s.svc.Catalog.CommentsVideo(t)
	if video == "" {
		v.video = ""
		if t.Source == media.SourceSpotify && !t.IsEpisode() {
			s.emptyIn(locales.CommentsWaitRecording())
		} else {
			s.emptyIn(locales.CommentsNotOnYouTube())
		}
		return
	}
	if v.video != video {
		v.reset(video, 0)
	}
	key := videoPageKey(video)
	page := fetch(s, key, func(ctx context.Context) (youtube.VideoPage, error) { return videoPageOf(s, ctx, video) })
	if page.done && page.answers != v.answers {
		if v.answers != 0 {
			v.reset(video, v.sort)
		}
		v.answers = page.answers
	}
	switch {
	case !page.done:
		s.loading()
		return
	case page.err != nil:
		s.commentsProblem(page.err, func() { s.forget(key) })
		return
	case page.value.CommentsOff:
		s.emptyIn(locales.CommentsOff())
		return
	}
	if !v.started {
		v.started = true
		s.askComments(video, s.sortToken(page.value))
	}
	s.commentsHead(page.value)
	switch {
	case !v.read && v.failed != nil:
		s.commentsProblem(v.failed, func() { s.askComments(video, s.sortToken(page.value)) })
		return
	case !v.read:
		s.loading()
		return
	case len(v.threads) == 0:
		s.emptyIn(locales.CommentsNoneYet())
		return
	}
	s.commentsList(where, t)
}

// sortToken is the token of the first page of the comments in the order
// chosen: Top's is the video page's own.
func (s *shell) sortToken(page youtube.VideoPage) string {
	v := &s.commentsView
	if v.sort > 0 && v.sort < len(v.sorts) {
		return v.sorts[v.sort].Token
	}
	return page.Comments
}

// commentsProblem tells why the comments couldn't be read, with Try
// again.
func (s *shell) commentsProblem(err error, retry func()) {
	ui.Column().Style(style.Padding(8, 16)).Children(func() { s.problem(err, retry) })
}

// commentsHead is the line over the comments: how many there are, and the
// switch of their order, from YouTube's sort menu, once a page told them.
func (s *shell) commentsHead(page youtube.VideoPage) {
	k := &s.lk
	v := &s.commentsView
	if v.count < 0 && len(v.sorts) < 2 {
		return
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.NoShrink(true), style.Gap(12), style.Align(style.Center), style.Wrap(true)).Padding(0, 24, 8).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if v.count >= 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.CommentsCount(int(v.count), numeral(int(v.count)))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
		}
		if len(v.sorts) >= 2 {
			sort := v.sort
			if s.segmented("comments-sort", locales.CommentsOrder(), &sort, locales.CommentsTop(), locales.CommentsNewest()) &&
				sort != v.sort {
				v.reset(v.video, sort)
				v.started = true
				s.askComments(v.video, s.sortToken(page))
			}
		}
	})
}

// askComments asks for the page of the comments of video at token, which
// goes after those read: a page that comes for another list, as the
// track's before, is dropped, and a repeated comment is too. A page that
// brings none new ends the list.
func (s *shell) askComments(video, token string) {
	v := &s.commentsView
	gen := v.gen
	v.asking, v.failed = true, nil
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		page, err := commentsOf(s, ctx, video, token)
		s.update(func() {
			if v.gen != gen || v.video != video {
				return
			}
			v.asking = false
			if err != nil {
				v.failed = err
				return
			}
			v.read = true
			if page.Count >= 0 {
				v.count = page.Count
			}
			if len(page.Sorts) >= 2 {
				v.sorts = page.Sorts
			}
			added := 0
			for _, cm := range page.Comments {
				if v.seen[cm.ID] {
					continue
				}
				v.seen[cm.ID] = true
				v.threads = append(v.threads, &commentThread{c: cm})
				added++
			}
			v.next = page.Next
			if added == 0 {
				v.next = ""
			}
		})
	}()
}

// askReplies asks for the page of the replies of th at token, as
// askComments asks for the comments.
func (s *shell) askReplies(th *commentThread, token string) {
	v := &s.commentsView
	gen, video := v.gen, v.video
	th.started, th.asking, th.failed = true, true, nil
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		page, err := commentsOf(s, ctx, video, token)
		s.update(func() {
			if v.gen != gen || v.video != video {
				return
			}
			th.asking = false
			if err != nil {
				th.failed = err
				return
			}
			if th.seen == nil {
				th.seen = map[string]bool{}
			}
			added := 0
			for _, cm := range page.Comments {
				if th.seen[cm.ID] {
					continue
				}
				th.seen[cm.ID] = true
				th.replies = append(th.replies, cm)
				added++
			}
			th.next = page.Next
			if added == 0 {
				th.next = ""
			}
		})
	}()
}

// commentRow is a row of the list of comments: a comment, a reply of
// one, or the foot of a thread's replies or of the list.
type commentRow struct {
	kind   commentRowKind
	thread *commentThread
	reply  int
}

// commentRowKind is what a row of the comments is.
type commentRowKind int

const (
	rowComment commentRowKind = iota
	rowReply
	rowRepliesFoot
	rowListFoot
)

// key is what the list knows the row by, which keeps its place as rows
// come above it.
func (r commentRow) key() string {
	switch r.kind {
	case rowComment:
		return "c-" + r.thread.c.ID
	case rowReply:
		return "r-" + r.thread.replies[r.reply].ID
	case rowRepliesFoot:
		return "f-" + r.thread.c.ID
	}
	return "foot"
}

// commentRows are the rows the list shows: each comment, then, while its
// replies are open, those read and their foot; then the list's foot.
func (v *commentsView) commentRows() []commentRow {
	rows := make([]commentRow, 0, len(v.threads)+1)
	for _, th := range v.threads {
		rows = append(rows, commentRow{kind: rowComment, thread: th})
		if !th.open {
			continue
		}
		for i := range th.replies {
			rows = append(rows, commentRow{kind: rowReply, thread: th, reply: i})
		}
		if th.asking || th.failed != nil || th.next != "" {
			rows = append(rows, commentRow{kind: rowRepliesFoot, thread: th})
		}
	}
	return append(rows, commentRow{kind: rowListFoot})
}

// commentsList is the list of the comments read, of t, which asks for
// the next page as its last row shown comes near the end.
func (s *shell) commentsList(where string, t media.Track) {
	v := &s.commentsView
	rows := v.commentRows()
	v.list.Key = func(i int) any { return rows[i].key() }
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.List(&v.list, len(rows), func(i int) {
		r := rows[i]
		switch r.kind {
		case rowComment:
			s.commentRow(t, r.thread.c, r.thread)
		case rowReply:
			s.commentRow(t, r.thread.replies[r.reply], nil)
		case rowRepliesFoot:
			s.repliesFoot(r.thread)
		default:
			s.commentsFoot()
		}
	}).Key("comments-"+where+"-"+v.video).
		Style(style.Grow(1), style.MinHeight(0)).Padding(0, 0, 16).HandleInput(func(ev ui.InputEvent) bool { return s.scrollsInside(ev) })
	if _, last := v.list.Visible(); last >= len(rows)-1-commentsNear && v.next != "" && !v.asking && v.failed == nil {
		s.askComments(v.video, v.next)
	}
}

// commentsFoot is the foot of the list: a spinner while a page comes, and
// why one failed, with Try again.
func (s *shell) commentsFoot() {
	v := &s.commentsView
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case v.asking:
		ui.Column().Style(style.Align(style.Center)).Children(func() { s.loading() })
	case v.failed != nil:
		s.commentsProblem(v.failed, func() { s.askComments(v.video, v.next) })
	default:
		ui.Box().Style(style.Height(1))
	}
}

// repliesFoot is the foot of a thread's replies: a spinner while they
// come, why they failed, with Try again, or Show more replies.
func (s *shell) repliesFoot(th *commentThread) {
	k := &s.lk
	row := ui.Row().Key("replies-foot-"+th.c.ID).Style(style.PaddingStart(24+40+40), style.PaddingEnd(16), style.Padding(4, 0, 4, 0))
	row.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case th.asking:
			ui.Spinner().Label(locales.WidgetsLoading()).Style(style.Width(16), style.Height(16))
		case th.failed != nil:
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				s.problem(th.failed, func() { s.askReplies(th, th.next) })
			})
		default:
			// TODO(mygo 1.0): linkOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			more := s.linkOf(k.sentence(locales.CommentsMoreReplies()), "").Style(style.FontSize(k.smallSize()))
			more.OnClick(func() {
				s.askReplies(th, th.next)
			})
		}
	})
}
