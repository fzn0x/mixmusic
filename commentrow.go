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
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("pin")).Style(style.FontSize(12), style.TextColor(k.muted))
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		name := ui.Text(cm.Author).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true), style.MinWidth(0))
		if cm.Creator {
			// As YouTube's website marks the creator's name.
			// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			name.Background(k.surface3).Radius(k.round(20)).PaddingX(6)
		}
		if cm.Verified {
			ui.Box().Key(key + "-verified").Label(locales.CommentsVerified()).Tooltip(locales.CommentsVerified()).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("check")).Style(style.FontSize(12), style.TextColor(k.muted))
			})
		}
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	text := ui.RichText(func() {
		for _, p := range cm.Parts {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case p.Link != "":
				s.linkOf(p.Text, "").Tooltip(p.Link).OnClick(func() {
					openWebPage(s, p.Link)
				})
			case p.Seek && ms(p.AtMs) < limit:
				// A track that loads isn't moved, as the lyrics don't move it.
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if s.linkOf(p.Text, "").Label(locales.EpisodePlayFrom(p.Text)).Clicked() && !s.st.Loading {
					s.p.Seek(ms(p.AtMs))
				}
			default:
				ui.Text(p.Text)
			}
		}
	}).Key(key+"-text").Style(style.FontSize(k.bodySize()), style.TextColor(k.text))
	if !longComment(cm.Text) {
		return
	}
	whole := v.whole[cm.ID]
	if !whole {
		// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
		text.MaxLines(commentLines)
	}
	label := locales.CommentsReadMore()
	if whole {
		label = locales.CommentsShowLess()
	}
	// TODO(mygo 1.0): this handler changes v.whole[cm.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	// TODO(mygo 1.0): linkOf no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	s.linkOf(k.sentence(label), "").Style(style.FontSize(k.smallSize())).OnClick(func() {
		v.whole[cm.ID] = !whole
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
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("thumbUp")).Style(style.FontSize(14), style.TextColor(k.muted))
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(compactCount(cm.Likes)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
			})
		}
		if cm.Hearted {
			ui.Box().Key(key + "-heart").Label(locales.CommentsHearted()).Tooltip(locales.CommentsHearted()).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	label := locales.CommentsReplies(th.c.Replies, numeral(th.c.Replies))
	if th.c.Replies <= 0 {
		label = locales.CommentsShowReplies()
	}
	if th.open {
		label = locales.CommentsHideReplies()
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Radius(k.round(28)), style.Cursor(style.CursorPointer)).Label(label)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.sentence(label)).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent), style.SingleLine(true))
	})
	// TODO(mygo 1.0): this handler changes th.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		th.open = !th.open
		if th.open && !th.started {
			s.askReplies(th, th.c.RepliesToken)
		}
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
