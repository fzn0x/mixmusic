package main

// A row of the comments (comments.go): a comment or a reply, as YouTube's
// website shows one. Its words are other people's, shown as text and
// never read as markup: the links YouTube marks in them open in the
// browser, and the times play the track from there.

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// A comment's text longer than commentLong letters, or of more than
// commentLines lines, shows its first commentLines lines, until More shows
// it whole.
const (
	commentLong  = 200
	commentLines = 4
)

// commentRow is the comment cm of the track t, or a reply when th is nil:
// its author's picture, name and marks, when it was written, its text,
// and its likes; a comment has the button of its replies.
func (s *shell) commentRow(t media.Track, cm youtube.Comment, th *commentThread) {
	k := &s.lk
	key, start, size := "c-"+cm.ID, float32(24), float32(32)
	if th == nil {
		key, start, size = "r-"+cm.ID, 24+44, 24
	}
	ui.Row().Key(key).Style(style.Gap(12), style.Padding(8, 16), style.PaddingStart(start), style.Align(style.Start)).Children(func() {
		s.cover(key+"-avatar", []media.Image{{URL: cm.Avatar, Width: 88, Height: 88}}, size, true)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			if cm.Pinned {
				ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
					ui.Icon(icon("pin")).Style(style.FontSize(12), style.TextColor(k.muted))
					ui.Text(locales.CommentsPinned()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
				})
			}
			s.commentByline(key, cm)
			s.commentText(key, cm)
			s.commentCounts(key, cm, th)
		})
	})
}

// commentByline is a comment's author, marked when the video's creator
// wrote it or the channel is verified, and when it was written.
func (s *shell) commentByline(key string, cm youtube.Comment) {
	k := &s.lk
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
		name := ui.Text(cm.Author).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true), style.MinWidth(0))
		if cm.Creator {
			// As YouTube's website marks the creator's name.
			name.Style(style.Background(k.surface3), style.Radius(k.round(20)), style.Padding(0, 6))
		}
		if cm.Verified {
			ui.Box().Key(key + "-verified").Label(locales.CommentsVerified()).Tooltip(locales.CommentsVerified()).Children(func() {
				ui.Icon(icon("check")).Style(style.FontSize(12), style.TextColor(k.muted))
			})
		}
		ui.Text(commentAge(cm)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
	})
}

// commentText is a comment's text: its links open in the browser, and its
// times within the track play it from there, as an episode's description
// does (episodedetails.go). A long one shows its first lines, with More.
func (s *shell) commentText(key string, cm youtube.Comment) {
	k := &s.lk
	if strings.TrimSpace(cm.Text) == "" {
		return
	}
	v := &s.commentsView
	limit := s.seekLimit(media.Track{}, media.EpisodeDetails{})
	text := s.linkedText(func() {
		for _, p := range cm.Parts {
			switch {
			case p.Link != "":
				s.linkOf(p.Text, "").Tooltip(p.Link).OnClick(func() {
					openWebPage(s, p.Link)
				})
			case p.Seek && ms(p.AtMs) < limit:
				// A track that loads isn't moved, as the lyrics don't move it.
				s.linkOf(p.Text, "").Label(locales.EpisodePlayFrom(p.Text)).OnClick(func() {
					if !s.st.Loading {
						s.p.Seek(ms(p.AtMs))
					}
				})
			default:
				ui.Text(p.Text)
			}
		}
	}).Key(key+"-text").Style(style.FontSize(k.bodySize()), style.TextColor(k.text))
	if !longComment(cm.Text) {
		return
	}
	whole := ui.NewSignal(v.whole[cm.ID])
	text.Style(style.When(func() bool { return !whole.Get() }, style.MaxLines(commentLines)))
	ui.DynamicOn(whole.Get, func(w bool) {
		label := locales.CommentsReadMore()
		if w {
			label = locales.CommentsShowLess()
		}
		s.linkOf(k.sentence(label), "").Key(key + "-more").Style(style.FontSize(k.smallSize())).OnClick(func() {
			whole.Set(!w)
			v.whole[cm.ID] = !w
		})
	})
}

// longComment reports whether a comment's text is long enough to fold.
func longComment(text string) bool {
	return utf8.RuneCountInString(text) > commentLong || strings.Count(text, "\n") >= commentLines
}

// commentCounts are a comment's likes, the creator's heart, and the
// button of its replies, when th is its thread and it has some.
func (s *shell) commentCounts(key string, cm youtube.Comment, th *commentThread) {
	k := &s.lk
	if cm.Likes <= 0 && !cm.Hearted && (th == nil || cm.RepliesToken == "") {
		return
	}
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		if cm.Likes > 0 {
			likes := locales.CommentsLikes(int(cm.Likes), compactCount(cm.Likes))
			ui.Row().Key(key+"-likes").Style(style.Gap(4), style.Align(style.Center)).Label(likes).Children(func() {
				ui.Icon(icon("thumbUp")).Style(style.FontSize(14), style.TextColor(k.muted))
				ui.Text(compactCount(cm.Likes)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
			})
		}
		if cm.Hearted {
			ui.Box().Key(key + "-heart").Label(locales.CommentsHearted()).Tooltip(locales.CommentsHearted()).Children(func() {
				ui.Icon(solidIcons["heart"]).Style(style.FontSize(14), style.TextColor(k.accent))
			})
		}
		if th != nil && cm.RepliesToken != "" {
			s.repliesButton(key, th)
		}
	})
}

// repliesButton opens the replies of th under it, and closes them; the
// first time, it asks for their first page.
func (s *shell) repliesButton(key string, th *commentThread) {
	k := &s.lk
	label := func() string {
		s.commentsVer().Get()
		switch {
		case th.open:
			return locales.CommentsHideReplies()
		case th.c.Replies <= 0:
			return locales.CommentsShowReplies()
		}
		return locales.CommentsReplies(th.c.Replies, numeral(th.c.Replies))
	}
	b := s.buttonBase().Key(key+"-replies").Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Radius(k.round(28)), style.Cursor(style.CursorPointer),
		style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover))).Label(label)
	b.Children(func() {
		ui.Text(func() string { return k.sentence(label()) }).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent), style.SingleLine(true))
	})
	b.OnClick(func() {
		th.open = !th.open
		if th.open && !th.started {
			s.askReplies(th, th.c.RepliesToken)
		}
		s.commentsTouch()
	})
}

// relativeUnits are the units of i18n's relative times, by those of a
// comment's age.
var relativeUnits = map[youtube.AgeUnit]i18n.RelativeTimeUnit{
	youtube.AgeSecond: i18n.RelativeSecond, youtube.AgeMinute: i18n.RelativeMinute, youtube.AgeHour: i18n.RelativeHour,
	youtube.AgeDay: i18n.RelativeDay, youtube.AgeWeek: i18n.RelativeWeek, youtube.AgeMonth: i18n.RelativeMonth,
	youtube.AgeYear: i18n.RelativeYear,
}

// commentAge is when a comment was written, as "7 years ago" in the app's
// language, and whether it was edited since: YouTube's own words, where
// they tell no time MixMusic reads.
func commentAge(cm youtube.Comment) string {
	when := cm.Published
	if u, ok := relativeUnits[cm.Ago.Unit]; ok && cm.Ago.N > 0 {
		when = i18n.FormatRelativeTime(i18n.Locale(), -float64(cm.Ago.N), u, i18n.RelativeTimeOptions{})
	}
	if cm.Edited {
		when = locales.CommentsEdited(when)
	}
	return when
}
