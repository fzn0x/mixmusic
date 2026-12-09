package main

// A row of the comments (comments.go): a comment or a reply, as YouTube's
// website shows one. Its words are other people's, shown as text and
// never read as markup: the links YouTube marks in them open in the
// browser, and the times play the track from there.

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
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
func (s *shell) commentRow(c *ui.Context, t media.Track, cm youtube.Comment, th *commentThread) {
	k := &s.lk
	key, start, size := "c-"+cm.ID, float32(24), float32(32)
	if th == nil {
		key, start, size = "r-"+cm.ID, 24+44, 24
	}
	ui.Row(c.Key(key)).Gap(12).Padding(8, 16).PaddingStart(start).AlignItems(ui.Start).Children(func() {
		s.cover(c, key+"-avatar", []media.Image{{URL: cm.Avatar, Width: 88, Height: 88}}, size, true)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			if cm.Pinned {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon("pin")).FontSize(12).TextColor(k.muted)
					ui.Text(c, locales.CommentsPinned()).FontSize(k.captionSize()).TextColor(k.muted)
				})
			}
			s.commentByline(c, key, cm)
			s.commentText(c, key, cm)
			s.commentCounts(c, key, cm, th)
		})
	})
}

// commentByline is a comment's author, marked when the video's creator
// wrote it or the channel is verified, and when it was written.
func (s *shell) commentByline(c *ui.Context, key string, cm youtube.Comment) {
	k := &s.lk
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		name := ui.Text(c, cm.Author).FontSize(k.smallSize()).FontWeight(k.leadWeight()).SingleLine().MinWidth(0)
		if cm.Creator {
			// As YouTube's website marks the creator's name.
			name.Background(k.surface3).Radius(k.round(20)).PaddingX(6)
		}
		if cm.Verified {
			ui.Box(c.Key(key + "-verified")).Label(locales.CommentsVerified()).Tooltip(locales.CommentsVerified()).Children(func() {
				ui.Icon(c, icon("check")).FontSize(12).TextColor(k.muted)
			})
		}
		ui.Text(c, commentAge(cm)).FontSize(k.captionSize()).TextColor(k.muted).SingleLine().MinWidth(0)
	})
}

// commentText is a comment's text: its links open in the browser, and its
// times within the track play it from there, as an episode's description
// does (episodedetails.go). A long one shows its first lines, with More.
func (s *shell) commentText(c *ui.Context, key string, cm youtube.Comment) {
	k := &s.lk
	if strings.TrimSpace(cm.Text) == "" {
		return
	}
	v := &s.commentsView
	limit := s.seekLimit(media.Track{}, media.EpisodeDetails{})
	text := ui.RichText(c.Key(key + "-text")).FontSize(k.bodySize()).TextColor(k.text).Children(func() {
		for _, p := range cm.Parts {
			switch {
			case p.Link != "":
				if s.linkOf(c, p.Text, "").Tooltip(p.Link).Clicked() {
					openWebPage(s, p.Link)
				}
			case p.Seek && ms(p.AtMs) < limit:
				// A track that loads isn't moved, as the lyrics don't move it.
				if s.linkOf(c, p.Text, "").Label(locales.EpisodePlayFrom(p.Text)).Clicked() && !s.st.Loading {
					s.p.Seek(ms(p.AtMs))
				}
			default:
				ui.Text(c, p.Text)
			}
		}
	})
	if !longComment(cm.Text) {
		return
	}
	whole := v.whole[cm.ID]
	if !whole {
		text.MaxLines(commentLines)
	}
	label := locales.CommentsReadMore()
	if whole {
		label = locales.CommentsShowLess()
	}
	if s.linkOf(c.Key(key+"-more"), k.sentence(label), "").FontSize(k.smallSize()).Clicked() {
		v.whole[cm.ID] = !whole
	}
}

// longComment reports whether a comment's text is long enough to fold.
func longComment(text string) bool {
	return utf8.RuneCountInString(text) > commentLong || strings.Count(text, "\n") >= commentLines
}

// commentCounts are a comment's likes, the creator's heart, and the
// button of its replies, when th is its thread and it has some.
func (s *shell) commentCounts(c *ui.Context, key string, cm youtube.Comment, th *commentThread) {
	k := &s.lk
	if cm.Likes <= 0 && !cm.Hearted && (th == nil || cm.RepliesToken == "") {
		return
	}
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		if cm.Likes > 0 {
			likes := locales.CommentsLikes(int(cm.Likes), compactCount(cm.Likes))
			ui.Row(c.Key(key + "-likes")).Gap(4).AlignItems(ui.Center).Label(likes).Children(func() {
				ui.Icon(c, icon("thumbUp")).FontSize(14).TextColor(k.muted)
				ui.Text(c, compactCount(cm.Likes)).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum")
			})
		}
		if cm.Hearted {
			ui.Box(c.Key(key + "-heart")).Label(locales.CommentsHearted()).Tooltip(locales.CommentsHearted()).Children(func() {
				ui.Icon(c, solidIcons["heart"]).FontSize(14).TextColor(k.accent)
			})
		}
		if th != nil && cm.RepliesToken != "" {
			s.repliesButton(c, key, th)
		}
	})
}

// repliesButton opens the replies of th under it, and closes them; the
// first time, it asks for their first page.
func (s *shell) repliesButton(c *ui.Context, key string, th *commentThread) {
	k := &s.lk
	label := locales.CommentsReplies(th.c.Replies, numeral(th.c.Replies))
	if th.c.Replies <= 0 {
		label = locales.CommentsShowReplies()
	}
	if th.open {
		label = locales.CommentsHideReplies()
	}
	b := s.buttonBase(c.Key(key + "-replies")).Height(28).PaddingX(10).Radius(k.round(28)).Label(label).Cursor(ui.CursorPointer)
	if b.Pressed() {
		b.Background(k.press)
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	b.Children(func() {
		ui.Text(c, k.sentence(label)).FontSize(k.smallSize()).TextColor(k.accent).SingleLine()
	})
	if b.Clicked() {
		th.open = !th.open
		if th.open && !th.started {
			s.askReplies(th, th.c.RepliesToken)
		}
	}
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
