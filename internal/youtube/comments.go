package youtube

// The comments of a video, and how many like it (#585), as YouTube's
// website shows them on the video's page. MixMusic reads them as a
// visitor, signed out, and writes none. YouTube documents none of it: its
// website asks for the video's page ("next" with the video's ID), whose
// comments section holds the token of their first page; that page, asked
// with the token, holds the comments' header, with their count and the
// sort menu, and their first threads, with the token of the next page; a
// thread's replies come the same way, with tokens of their own. The
// comments come in two shapes: today's, a view model for each comment
// whose words, author and counts are entities of the answer's
// frameworkUpdates, and the older commentRenderer, which held them itself.

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// VideoPage is what the page of a video on YouTube's website tells of it:
// how many people like it, and where its comments start.
type VideoPage struct {
	VideoID string
	// Likes is how many people like the video, exactly, or -1 where the
	// page shows no count, as when its uploader hides it.
	Likes int64
	// Comments is the token of the first page of the video's comments, ""
	// when there are none to read.
	Comments string
	// CommentsOff is set when the video's comments are turned off, as they
	// are for a video made for children, or have a live chat in their
	// place.
	CommentsOff bool
}

// CommentsPage is a page of a video's comments, or of a comment's
// replies.
type CommentsPage struct {
	// Count is how many comments the video has, as YouTube counts them:
	// the first page of a sort tells it, the others -1.
	Count int64
	// Sorts are the orders of the comments the first page offers, as
	// YouTube's sort menu has them: Top, then Newest.
	Sorts []CommentSort
	// Comments are the page's comments, or replies, in their order.
	Comments []Comment
	// Next is the token of the next page, "" at the end.
	Next string
}

// CommentSort is an order of the comments: its title in YouTube's words,
// the token of its first page, and whether the page is in it.
type CommentSort struct {
	Title    string
	Token    string
	Selected bool
}

// Comment is a comment of a video, or a reply to one.
type Comment struct {
	ID     string
	Author string
	// Avatar is the address of the author's picture.
	Avatar string
	// Published is when YouTube says it was written, in its words, as "7
	// years ago", and Ago is that, read; Edited is set once it was edited.
	Published string
	Ago       Age
	Edited    bool
	// Text is what it says, and Parts the same, cut where it links
	// somewhere or names a time in the video.
	Text  string
	Parts []CommentPart
	// Likes is how many like it, as YouTube rounds it.
	Likes int64
	// Replies counts its replies, and RepliesToken is the token of their
	// first page.
	Replies      int
	RepliesToken string
	// Pinned is set for the comment the video's creator pinned, Hearted
	// for one the creator gave a heart, Creator for one the creator wrote,
	// Verified for one of a verified channel, and Artist for one of an
	// official artist's channel.
	Pinned, Hearted, Creator, Verified, Artist bool
}

// CommentPart is a piece of a comment's text: plain, a link, or a time in
// the video.
type CommentPart struct {
	Text string
	// URL is where a link goes: an http or https address.
	URL string
	// At is the time in the video the part names, when Time is set, as
	// "2:15" does.
	At   time.Duration
	Time bool
}

// Age is how long ago a comment was written, as YouTube rounds it: N of
// Unit, which is AgeUnknown when YouTube's words didn't say.
type Age struct {
	N    int
	Unit AgeUnit
}

// AgeUnit is the unit of an Age.
type AgeUnit int

// The units of an Age.
const (
	AgeUnknown AgeUnit = iota
	AgeSecond
	AgeMinute
	AgeHour
	AgeDay
	AgeWeek
	AgeMonth
	AgeYear
)

// VideoPage reads the page of the video videoID on YouTube's website, as
// a visitor, signed out, as VideoLyricsContext does. It returns
// ErrNotFound for a video YouTube has none of.
func (c *Client) VideoPage(ctx context.Context, videoID string) (VideoPage, error) {
	if videoID == "" {
		return VideoPage{}, ErrNotFound
	}
	n, err := c.callWith(ctx, webClient, "next", map[string]any{"videoId": videoID}, nil,
		callOptions{baseURL: c.webOrigin(), anonymous: true})
	if err != nil {
		return VideoPage{}, err
	}
	return parseVideoPage(n, videoID)
}

// Comments reads the page of comments, or of replies, at token, of the
// video videoID, as a visitor, signed out.
func (c *Client) Comments(ctx context.Context, videoID, token string) (CommentsPage, error) {
	if token == "" {
		return CommentsPage{}, ErrNotFound
	}
	n, err := c.callWith(ctx, webClient, "next", map[string]any{"continuation": token}, nil,
		callOptions{baseURL: c.webOrigin(), anonymous: true})
	if err != nil {
		return CommentsPage{}, err
	}
	return parseComments(n, videoID), nil
}

// parseVideoPage reads the page of videoID: an answer of another video, or
// of none, is ErrNotFound, as YouTube answers so for a video it doesn't
// have.
func parseVideoPage(n node, videoID string) (VideoPage, error) {
	if n.get("currentVideoEndpoint", "watchEndpoint", "videoId").str() != videoID {
		return VideoPage{}, ErrNotFound
	}
	page := VideoPage{VideoID: videoID, Likes: -1}
	contents := n.get("contents", "twoColumnWatchNextResults", "results", "results", "contents").list()
	for _, item := range contents {
		buttons := item.get("videoPrimaryInfoRenderer", "videoActions", "menuRenderer", "topLevelButtons").list()
		for _, b := range buttons {
			if likes, ok := likeCount(b.get("segmentedLikeDislikeButtonViewModel", "likeCountEntity")); ok {
				page.Likes = likes
			}
		}
	}
	if page.Likes < 0 {
		if likes, ok := likeCount(n.find("likeCountEntity")); ok {
			page.Likes = likes
		}
	}
	// The comments' section under the video, and the panel beside it,
	// which some pages have alone.
	var section node
	for _, item := range contents {
		if s := item.get("itemSectionRenderer"); s.get("sectionIdentifier").str() == "comment-item-section" {
			section = s
			break
		}
	}
	if !section.exists() {
		for _, p := range n.get("engagementPanels").list() {
			panel := p.get("engagementPanelSectionListRenderer")
			if panel.get("panelIdentifier").str() != "engagement-panel-comments-section" {
				continue
			}
			for _, s := range panel.get("content", "sectionListRenderer", "contents").list() {
				if s := s.get("itemSectionRenderer"); s.exists() {
					section = s
					break
				}
			}
		}
	}
	page.Comments = continuationOf(section.get("contents").list())
	// A section with no comments to read says they're turned off; a live
	// stream with a chat has no section.
	page.CommentsOff = page.Comments == ""
	return page, nil
}

// likeCount reads how many like a video from its like button's entity:
// the exact count a visitor, who likes it not, sees.
func likeCount(e node) (int64, bool) {
	if n, err := strconv.ParseInt(e.get("likeCountIfIndifferentNumber").str(), 10, 64); err == nil && n >= 0 {
		return n, true
	}
	if n, ok := parseCount(e.get("expandedLikeCountIfIndifferent", "content").str()); ok {
		return n, true
	}
	return 0, false
}

// continuationOf is the token of the page that goes on from items, as a
// continuationItemRenderer among them holds it: in its endpoint, or in
// the command of its button, as replies' "Show more replies" has it.
func continuationOf(items []node) string {
	for _, it := range items {
		r := it.get("continuationItemRenderer")
		if !r.exists() {
			continue
		}
		if tok := r.get("continuationEndpoint", "continuationCommand", "token").str(); tok != "" {
			return tok
		}
		if tok := r.get("button", "buttonRenderer", "command", "continuationCommand", "token").str(); tok != "" {
			return tok
		}
	}
	return ""
}

// parseComments reads a page of comments or replies of videoID, of
// either shape.
func parseComments(n node, videoID string) CommentsPage {
	entities := map[string]node{}
	for _, m := range n.get("frameworkUpdates", "entityBatchUpdate", "mutations").list() {
		_, payload := payloadOf(m.get("payload"))
		key := payload.get("key").str()
		if key == "" {
			key = m.get("entityKey").str()
		}
		if key != "" {
			entities[key] = payload
		}
	}
	page := CommentsPage{Count: -1}
	for _, ep := range n.get("onResponseReceivedEndpoints").list() {
		for _, action := range []string{"reloadContinuationItemsCommand", "appendContinuationItemsAction"} {
			items := ep.get(action, "continuationItems").list()
			for _, it := range items {
				switch {
				case it.get("commentsHeaderRenderer").exists():
					readHeader(&page, it.get("commentsHeaderRenderer"))
				case it.get("commentThreadRenderer").exists():
					t := it.get("commentThreadRenderer")
					c, ok := commentOf(t, entities, videoID)
					if !ok {
						continue
					}
					replies := t.get("replies", "commentRepliesRenderer")
					c.RepliesToken = continuationOf(slices.Concat(replies.get("contents").list(), replies.get("subThreads").list()))
					if c.Replies == 0 && c.RepliesToken != "" {
						c.Replies = repliesShown(replies)
					}
					page.Comments = append(page.Comments, c)
				case it.get("commentViewModel").exists(), it.get("commentRenderer").exists():
					if c, ok := commentOf(it, entities, videoID); ok {
						page.Comments = append(page.Comments, c)
					}
				}
			}
			if tok := continuationOf(items); tok != "" {
				page.Next = tok
			}
		}
	}
	return page
}

// payloadOf is the one payload of a mutation of entities, by its kind.
func payloadOf(p node) (string, node) {
	m, _ := p.v.(map[string]any)
	for k, v := range m {
		return k, node{v}
	}
	return "", node{}
}

// readHeader reads the comments' header into page: their count, exact
// where YouTube writes it out, and the sort menu.
func readHeader(page *CommentsPage, h node) {
	runs := h.get("countText").runs()
	if len(runs) > 0 {
		if n, ok := parseCount(strings.TrimSpace(runs[0].get("text").str())); ok {
			page.Count = n
		}
	}
	if page.Count < 0 {
		if n, ok := parseCount(strings.TrimSpace(h.get("commentsCount").text())); ok {
			page.Count = n
		}
	}
	for _, it := range h.get("sortMenu", "sortFilterSubMenuRenderer", "subMenuItems").list() {
		tok := it.get("serviceEndpoint", "continuationCommand", "token").str()
		if tok == "" {
			tok = it.get("continuation", "reloadContinuationData", "continuation").str()
		}
		if tok == "" {
			continue
		}
		page.Sorts = append(page.Sorts, CommentSort{Title: it.get("title").str(), Token: tok, Selected: it.get("selected").boolean()})
	}
}

// repliesShown reads how many replies a thread has from its button, as
// "745 replies", for a thread that doesn't count them itself.
func repliesShown(r node) int {
	text := r.get("viewReplies", "buttonRenderer", "text").text()
	num, _, _ := strings.Cut(text, " ")
	if n, ok := parseCount(num); ok {
		return int(n)
	}
	return 0
}

// commentOf reads a comment, or a reply, of either shape: a thread or an
// item holding today's view model, whose entities are among entities, or
// the older commentRenderer.
func commentOf(it node, entities map[string]node, videoID string) (Comment, bool) {
	if vm := it.get("commentViewModel", "commentViewModel"); vm.exists() {
		return commentOfModel(vm, entities, videoID)
	}
	if vm := it.get("commentViewModel"); vm.exists() {
		return commentOfModel(vm, entities, videoID)
	}
	if r := it.get("comment", "commentRenderer"); r.exists() {
		return commentOfRenderer(r, videoID)
	}
	if r := it.get("commentRenderer"); r.exists() {
		return commentOfRenderer(r, videoID)
	}
	return Comment{}, false
}

// commentOfModel reads a comment of today's shape, from its view model vm
// and the entities its keys name.
func commentOfModel(vm node, entities map[string]node, videoID string) (Comment, bool) {
	e, ok := entities[vm.get("commentKey").str()]
	if !ok {
		return Comment{}, false
	}
	p := e.get("properties")
	c := Comment{
		ID:       p.get("commentId").str(),
		Author:   e.get("author", "displayName").str(),
		Avatar:   e.get("author", "avatarThumbnailUrl").str(),
		Creator:  e.get("author", "isCreator").boolean(),
		Verified: e.get("author", "isVerified").boolean(),
		Artist:   e.get("author", "isArtist").boolean(),
		Pinned:   vm.get("pinnedText").exists(),
	}
	if c.ID == "" {
		c.ID = vm.get("commentId").str()
	}
	if c.ID == "" {
		return Comment{}, false
	}
	c.Published, c.Ago, c.Edited = published(p.get("publishedTime").str())
	content := p.get("content")
	c.Text = content.get("content").str()
	c.Parts = partsOfRuns(c.Text, content.get("commandRuns").list(), videoID)
	toolbar := e.get("toolbar")
	if n, ok := parseCount(toolbar.get("likeCountNotliked").str()); ok {
		c.Likes = n
	}
	if n, ok := parseCount(toolbar.get("replyCount").str()); ok {
		c.Replies = int(n)
	}
	state := entities[vm.get("toolbarStateKey").str()]
	if !state.exists() {
		state = entities[p.get("toolbarStateKey").str()]
	}
	c.Hearted = state.get("heartState").str() == "TOOLBAR_HEART_STATE_HEARTED"
	return c, true
}

// commentOfRenderer reads a comment of the older shape, the
// commentRenderer r.
func commentOfRenderer(r node, videoID string) (Comment, bool) {
	c := Comment{
		ID:      r.get("commentId").str(),
		Author:  r.get("authorText").text(),
		Creator: r.get("authorIsChannelOwner").boolean(),
		Pinned:  r.get("pinnedCommentBadge").exists(),
		Replies: r.get("replyCount").number(),
	}
	if c.ID == "" {
		return Comment{}, false
	}
	if thumbs := r.get("authorThumbnail", "thumbnails").list(); len(thumbs) > 0 {
		c.Avatar = thumbs[len(thumbs)-1].get("url").str()
	}
	c.Published, c.Ago, c.Edited = published(r.get("publishedTimeText").text())
	c.Text, c.Parts = partsOfTextRuns(r.get("contentText"), videoID)
	if n, ok := parseCount(strings.TrimSpace(r.get("voteCount").text())); ok {
		c.Likes = n
	}
	if heart := r.get("actionButtons", "commentActionButtonsRenderer", "creatorHeart", "creatorHeartRenderer"); heart.exists() {
		hearted := heart.get("isHearted")
		c.Hearted = !hearted.exists() || hearted.boolean()
	}
	switch r.get("authorCommentBadge", "authorCommentBadgeRenderer", "icon", "iconType").str() {
	case "CHECK_CIRCLE_THICK", "CHECK":
		c.Verified = true
	case "OFFICIAL_ARTIST_BADGE":
		c.Verified, c.Artist = true, true
	}
	return c, true
}

// ageRe reads YouTube's English words for how long ago a comment was
// written, as "7 years ago" or "1 day ago (edited)".
var ageRe = regexp.MustCompile(`^(\d+) (second|minute|hour|day|week|month|year)s? ago`)

// ageUnits are the units of ageRe's words.
var ageUnits = map[string]AgeUnit{"second": AgeSecond, "minute": AgeMinute, "hour": AgeHour, "day": AgeDay,
	"week": AgeWeek, "month": AgeMonth, "year": AgeYear}

// published reads when a comment was written, as YouTube says it: its
// words without the mark of an edit, how long ago that is, and whether it
// was edited.
func published(s string) (string, Age, bool) {
	s = strings.TrimSpace(s)
	words, edited := strings.CutSuffix(s, "(edited)")
	words = strings.TrimSpace(words)
	var age Age
	if m := ageRe.FindStringSubmatch(words); m != nil {
		n, _ := strconv.Atoi(m[1])
		age = Age{N: n, Unit: ageUnits[m[2]]}
	}
	return words, age, edited
}

// partsOfRuns cuts text, a comment of today's shape, where its command
// runs link somewhere or name a time in videoID: each run starts and runs
// so many UTF-16 code units, as JavaScript counts a string.
func partsOfRuns(text string, runs []node, videoID string) []CommentPart {
	units := utf16.Encode([]rune(text))
	type span struct {
		from, to int
		part     CommentPart
	}
	var spans []span
	for _, r := range runs {
		from, n := r.get("startIndex").number(), r.get("length").number()
		if from < 0 || n <= 0 || from+n > len(units) {
			continue
		}
		part, ok := linkOf(r.get("onTap", "innertubeCommand"), videoID)
		if !ok {
			continue
		}
		spans = append(spans, span{from, from + n, part})
	}
	slices.SortFunc(spans, func(a, b span) int { return a.from - b.from })
	var parts []CommentPart
	at := 0
	for _, s := range spans {
		if s.from < at {
			continue
		}
		parts = append(parts, plainParts(string(utf16.Decode(units[at:s.from])))...)
		s.part.Text = string(utf16.Decode(units[s.from:s.to]))
		parts = append(parts, s.part)
		at = s.to
	}
	return append(parts, plainParts(string(utf16.Decode(units[at:])))...)
}

// partsOfTextRuns reads a comment of the older shape: the text of its
// runs, and its parts, a run with an endpoint linking somewhere or naming
// a time in videoID.
func partsOfTextRuns(t node, videoID string) (string, []CommentPart) {
	if s := t.get("simpleText").str(); s != "" {
		return s, plainParts(s)
	}
	var b strings.Builder
	var parts []CommentPart
	for _, r := range t.runs() {
		text := r.get("text").str()
		b.WriteString(text)
		if part, ok := linkOf(r.get("navigationEndpoint"), videoID); ok && text != "" {
			part.Text = text
			parts = append(parts, part)
			continue
		}
		parts = append(parts, plainParts(text)...)
	}
	return b.String(), parts
}

// linkOf reads where a command of a comment goes: a time in videoID, the
// page of another video, a channel or a hashtag on YouTube, or an address
// YouTube leads to through its redirect. It is false for a command that
// goes nowhere a browser can open.
func linkOf(cmd node, videoID string) (CommentPart, bool) {
	if w := cmd.get("watchEndpoint"); w.exists() {
		id := w.get("videoId").str()
		secs := w.get("startTimeSeconds")
		if id == videoID && secs.exists() {
			return CommentPart{At: time.Duration(secs.number()) * time.Second, Time: true}, true
		}
		if id != "" {
			u := webBaseURL + "/watch?v=" + url.QueryEscape(id)
			if secs.exists() {
				u += "&t=" + strconv.Itoa(secs.number()) + "s"
			}
			return CommentPart{URL: u}, true
		}
	}
	raw := cmd.get("urlEndpoint", "url").str()
	if raw == "" {
		raw = cmd.get("browseEndpoint", "canonicalBaseUrl").str()
	}
	if raw == "" {
		raw = cmd.get("commandMetadata", "webCommandMetadata", "url").str()
	}
	if raw == "" {
		return CommentPart{}, false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return CommentPart{}, false
	}
	base, _ := url.Parse(webBaseURL + "/")
	u = base.ResolveReference(u)
	// YouTube leads the links of comments through its redirect, which asks
	// for a token of the page: the address it leads to opens as well.
	if strings.HasSuffix(u.Hostname(), "youtube.com") && u.Path == "/redirect" {
		if q, err := url.Parse(u.Query().Get("q")); err == nil && q.Host != "" {
			u = q
		}
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return CommentPart{}, false
	}
	return CommentPart{URL: u.String()}, true
}

// timeRe finds a time in plain text, as "2:15" or "1:02:03"; plainParts
// takes those that stand alone, with no digit or colon beside them.
var timeRe = regexp.MustCompile(`(?:(\d{1,2}):)?(\d{1,2}):(\d{2})`)

// plainParts cuts plain text where it names a time, as "2:15", which
// YouTube may have left unlinked: the rest stays text.
func plainParts(text string) []CommentPart {
	if text == "" {
		return nil
	}
	var parts []CommentPart
	at := 0
	for _, m := range timeRe.FindAllStringSubmatchIndex(text, -1) {
		from, to := m[0], m[1]
		if from > 0 && strings.ContainsAny(text[from-1:from], "0123456789:") ||
			to < len(text) && strings.ContainsAny(text[to:to+1], "0123456789:") {
			continue
		}
		h := 0
		if m[2] >= 0 {
			h, _ = strconv.Atoi(text[m[2]:m[3]])
		}
		mins, _ := strconv.Atoi(text[m[4]:m[5]])
		secs, _ := strconv.Atoi(text[m[6]:m[7]])
		if secs >= 60 || m[2] >= 0 && mins >= 60 {
			continue
		}
		if from > at {
			parts = append(parts, CommentPart{Text: text[at:from]})
		}
		at = to
		d := time.Duration((h*60+mins)*60+secs) * time.Second
		parts = append(parts, CommentPart{Text: text[from:to], At: d, Time: true})
	}
	if at < len(text) {
		parts = append(parts, CommentPart{Text: text[at:]})
	}
	return parts
}
