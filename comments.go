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
	"github.com/fzn0x/mixmusic/internal/settings"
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
	shown := ui.NewMemo(func() bool {
		room.ver.Get()
		open, was := s.panelOpenNow(panelComments), room.comments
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
		room.take(was, room.comments, roomComments)
		return room.comments
	})
	room.tell(shown)
	ui.Show(shown, func() {
		open := func() bool { return s.panelOpenNow(panelComments) }
		s.asToggle(s.iconButtonLive("comments", is("comments"), is(locales.CommentsTitle()), open, 18), open, func() {
			s.togglePanel(panelComments)
		})
	}, func() {
		// Without the gap before it.
		ui.Row().Key("comments-slot").Style(style.NoShrink(true), style.MarginEnd(-4))
	})
}

// panelOpenNow is panelOpen as a binding follows it.
func (s *shell) panelOpenNow(p string) bool {
	s.panel.Get()
	return s.panelOpen(p)
}

// commentsPanel is the side panel of the comments.
func (s *shell) commentsPanel() {
	s.panelHead(locales.CommentsTitle(), nil)
	s.comments("panel")
}

// hidesComments reports whether the user hid the comments on this phone or
// tablet (#1589): Now playing has no page, button or command of theirs.
func (s *shell) hidesComments() bool { return s.set.HideComments && onPhone && !television() }

func init() { addSettings(videoRows, 35, (*shell).hideCommentsRow) }

// hideCommentsRow leaves the comments out of Now playing on a phone or a
// tablet. A computer and a TV hide their button as they arrange the player
// bar.
func (s *shell) hideCommentsRow() {
	if !onPhone || television() {
		return
	}
	s.row(locales.CommentsHideTitle(), locales.CommentsHideDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.HideComments }, locales.CommentsHideTitle(), func() {
			if s.hidesComments() && s.panel.Peek() == panelComments {
				s.showPanel("")
			}
		}).Key("hide-comments")
	}, "now playing", "tab", "youtube", "replies")
}

// sheetCommentsPage is the now playing sheet's page of the comments.
func (s *shell) sheetCommentsPage() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { s.comments("sheet") })
}

// commentsBump tells the comments' views that what was read of them changed,
// beside the main thread or in a binding.
func (s *shell) commentsBump() {
	s.update(func() {
		s.commentsVer().Set(s.commentsVer().Peek() + 1)
	})
}

// commentsPhase is what the comments show now.
type commentsPhase struct {
	kind  int
	video string
	gen   int
}

// What the comments show.
const (
	cmNoTrack = iota
	cmWaitRecording
	cmNotOnYouTube
	cmLoadingPage
	cmPageFailed
	cmOff
	cmReadFailed
	cmLoading
	cmNone
	cmList
)

// comments shows the comments of the track that plays, where says in
// which view: "panel" or "sheet". It follows the track, what was read and
// what failed; the list shows what comes in place.
func (s *shell) comments(where string) {
	v := &s.commentsView
	ver, pg := s.commentsVer(), s.cur
	if pg != nil {
		pg = s.partOf(pg)
	}
	// A refresh of the page, or of the panel, reads the video's again, and
	// not those of the tracks before it.
	leave := func() {
		if pg != nil && len(pg.keys) > 0 {
			clear(pg.keys)
			s.partsChanged()
		}
	}
	pageOf := func(video string) (page *loaded[youtube.VideoPage]) {
		s.inPage(pg, func() {
			page = fetch(s, videoPageKey(video), func(ctx context.Context) (youtube.VideoPage, error) { return videoPageOf(s, ctx, video) })
		})
		return page
	}
	phase := func() commentsPhase {
		s.curEntry.Get()
		ver.Get()
		cur, ok := s.play.Peek().Current()
		if !ok {
			leave()
			return commentsPhase{kind: cmNoTrack}
		}
		track := cur.Track
		video := s.svc.Catalog.CommentsVideo(track)
		if video == "" {
			v.video = ""
			leave()
			if track.Source == media.SourceSpotify && !track.IsEpisode() {
				return commentsPhase{kind: cmWaitRecording}
			}
			return commentsPhase{kind: cmNotOnYouTube}
		}
		if v.video != video {
			v.reset(video, 0)
		}
		if pg != nil && !pg.keys[videoPageKey(video)] {
			leave()
		}
		page := pageOf(video)
		if page.done && page.answers != v.answers {
			if v.answers != 0 {
				v.reset(video, v.sort)
			}
			v.answers = page.answers
		}
		ph := commentsPhase{video: video, gen: v.gen}
		switch {
		case !page.done:
			ph.kind = cmLoadingPage
		case page.err != nil:
			ph.kind = cmPageFailed
		case page.value.CommentsOff:
			ph.kind = cmOff
		default:
			if !v.started {
				v.started = true
				s.askComments(video, s.sortToken(page.value))
			}
			switch {
			case !v.read && v.failed != nil:
				ph.kind = cmReadFailed
			case !v.read:
				ph.kind = cmLoading
			case len(v.threads) == 0:
				ph.kind = cmNone
			default:
				ph.kind = cmList
			}
		}
		return ph
	}
	ui.DynamicOn(phase, func(ph commentsPhase) {
		key := videoPageKey(ph.video)
		page := &loaded[youtube.VideoPage]{}
		if ph.video != "" {
			// phase followed the page: here it is read once.
			page = ui.Untrack(func() *loaded[youtube.VideoPage] { return pageOf(ph.video) })
		}
		switch ph.kind {
		case cmNoTrack:
			s.emptyIn(locales.CommentsPlayToSee())
		case cmWaitRecording:
			s.emptyIn(locales.CommentsWaitRecording())
		case cmNotOnYouTube:
			s.emptyIn(locales.CommentsNotOnYouTube())
		case cmLoadingPage, cmLoading:
			s.loading()
		case cmPageFailed:
			s.commentsProblem(page.err, func() { s.forget(key) })
		case cmOff:
			s.emptyIn(locales.CommentsOff())
		case cmReadFailed:
			s.commentsHead(page.value)
			s.commentsProblem(v.failed, func() {
				s.askComments(ph.video, s.sortToken(page.value))
				s.commentsBump()
			})
		case cmNone:
			s.commentsHead(page.value)
			s.emptyIn(locales.CommentsNoneYet())
		default:
			s.commentsHead(page.value)
			cur, _ := s.play.Peek().Current()
			s.commentsList(where, cur.Track)
		}
	})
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
	ui.Row().Style(style.NoShrink(true), style.Gap(12), style.Align(style.Center), style.Wrap(true), style.Padding(0, 24, 8)).Children(func() {
		if v.count >= 0 {
			ui.Text(locales.CommentsCount(int(v.count), numeral(int(v.count)))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0), style.When(k.large(), style.Basis(style.Auto)))
		}
		if len(v.sorts) >= 2 {
			sort := ui.NewSignal(v.sort)
			s.segmented("comments-sort", locales.CommentsOrder(), sort, func() {
				if sort.Peek() == v.sort {
					return
				}
				v.reset(v.video, sort.Peek())
				v.started = true
				s.askComments(v.video, s.sortToken(page))
				s.commentsBump()
			}, locales.CommentsTop(), locales.CommentsNewest())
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
	s.commentsBump()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		page, err := commentsOf(s, ctx, video, token)
		s.update(func() {
			defer s.commentsTouch()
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
	s.commentsBump()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		page, err := commentsOf(s, ctx, video, token)
		s.update(func() {
			defer s.commentsTouch()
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
	if v.asking || v.failed != nil {
		rows = append(rows, commentRow{kind: rowListFoot})
	}
	return rows
}

// commentsList is the list of the comments read, of t, which asks for
// the next page as its last row shown comes near the end.
func (s *shell) commentsList(where string, t media.Track) {
	v := &s.commentsView
	ver := s.commentsVer()
	list := ui.List(func() []commentRow {
		ver.Get()
		return v.commentRows()
	}, commentRow.key, func(r commentRow, _ ui.ListRow) {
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
	}).NearEnd(commentsNear).EndReached(func(int) {
		if v.next != "" && !v.asking && v.failed == nil {
			s.askComments(v.video, v.next)
		}
	}).Key("comments-"+where+"-"+v.video).Label(locales.CommentsTitle()).
		Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 0, 16))
	s.readsIn(list)
}

// commentsFoot is the foot of the list: a spinner while a page comes, and
// why one failed, with Try again.
func (s *shell) commentsFoot() {
	v := &s.commentsView
	ui.DynamicOn(func() bool {
		s.commentsVer().Get()
		return v.failed != nil
	}, func(failed bool) {
		if failed {
			s.commentsProblem(v.failed, func() { s.askComments(v.video, v.next) })
		} else {
			ui.Column().Style(style.Align(style.Center)).Children(func() { s.loading() })
		}
	})
}

// repliesFoot is the foot of a thread's replies: a spinner while they
// come, why they failed, with Try again, or Show more replies.
func (s *shell) repliesFoot(th *commentThread) {
	k := &s.lk
	row := ui.Row().Key("replies-foot-"+th.c.ID).Style(style.PaddingStart(24+40+40), style.PaddingEnd(16), style.PaddingY(4))
	row.Children(func() {
		ui.DynamicOn(func() int {
			s.commentsVer().Get()
			switch {
			case th.asking:
				return 1
			case th.failed != nil:
				return 2
			}
			return 0
		}, func(kind int) {
			switch kind {
			case 1:
				ui.Spinner().Label(locales.WidgetsLoading()).Style(style.Width(16), style.Height(16))
			case 2:
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					s.problem(th.failed, func() { s.askReplies(th, th.next) })
				})
			default:
				more := s.linkOf(k.sentence(locales.CommentsMoreReplies()), "").Key("more-replies-" + th.c.ID).Style(style.FontSize(k.smallSize()))
				more.OnClick(func() {
					s.askReplies(th, th.next)
				})
			}
		})
	})
}

// commentsTouch tells the comments' views that what was read changed, on
// the main thread.
func (s *shell) commentsTouch() { s.commentsVer().Set(s.commentsVer().Peek() + 1) }
