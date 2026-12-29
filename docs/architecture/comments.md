# The comments

The comments of the track that plays show in a side panel, beside the
lyrics and Up next, and the likes, credits and concerts of a track's video in
Track info (#585, #1815).
They are YouTube's, read from its website as a visitor, signed out:
MixMusic reads comments only, and posts no comment, reply or vote as the
user's account. YouTube documents none of it.

- **The video's page** (`internal/youtube/comments.go`, `VideoPage`) is
  the website's `next` for the video's ID, asked of `www.youtube.com` as
  its `WEB` client, anonymously, as the AI label is (`label.go`): no
  cookies, no visitor ID. An answer of another video is `ErrNotFound`.
  The like button's entity (`likeCountEntity`) tells the exact count a
  visitor sees (`likeCountIfIndifferentNumber`, else the count written
  out); a page without one says -1, as when the uploader hides it. The
  comments' section under the video (`comment-item-section`), else the
  one of the panel beside it (`engagement-panel-comments-section`), holds
  the token of their first page; a section without one, as "Comments are
  turned off", or none, as a live stream with a live chat has, is
  `CommentsOff`.
- **A page of comments** (`Comments`) is `next` with a token. Its
  `onResponseReceivedEndpoints` reload or append items: the header
  (`commentsHeaderRenderer`), with the count written out and the sort
  menu, whose items hold the first token of Top and of Newest; the
  threads (`commentThreadRenderer`), each with the token of its replies;
  a reply (`commentViewModel` alone); and a `continuationItemRenderer`,
  whose endpoint, or the command of its button for Show more replies,
  holds the next page's token. Today's comments are a view model whose
  keys name entities of the answer's `frameworkUpdates`: a
  `commentEntityPayload` with the author, the text, its age as YouTube
  words it ("7 years ago (edited)"), the likes and the count of replies,
  and an `engagementToolbarStateEntityPayload` with the creator's heart.
  The older `commentRenderer`, which held them itself, is read too. The
  text's command runs start and run in UTF-16 code units, as JavaScript
  counts: a run to a time of the same video seeks, a run to another
  video, a channel or a hashtag opens its page, and a link through
  YouTube's redirect opens where it leads (`descriptionLink`, as an
  episode's description has them), only http and https. A time left
  unlinked in the text, as "2:15", seeks too. The parts are
  `media.TextRun`s, an episode's description's. The fixtures in
  `testdata/` are answers recorded signed out, trimmed to what is read;
  `MIXMUSIC_LIVE=1 go test ./internal/youtube -run LiveComments` reads a
  video's likes, its comments, a second page, the newest, a thread's
  replies, and a video whose comments are off from YouTube itself.
- **The app** (`internal/app/comments.go`): `Catalog.CommentsVideo` is
  the track's own video, or the YouTube Music recording the matcher found
  for a Spotify track (`Catalog.videoID`), "" for the others and for a
  Spotify track not matched yet. `VideoPage` and `Comments` ask the
  client.
- **The button** (`commentsButton`) sits beside the lyrics' and the
  queue's in the player bar, in the room `outputRoom` measures: it gives
  way to the device button, which a bar 1280 wide has room for alone, and
  the moon gives way to it (`outputSlot.commentsWait`), each showing once
  there is room for it and a little more, and while it showed, until none
  is left. It always shows while the comments do, to hide them.
- **The panel** (`comments.go`, `commentrow.go`) is `panelComments`, kept
  as the side panel shown in `settings.json` (`panel`), and on a phone
  and in two panes the now playing sheet's fourth page (`sheetComments`),
  whose chips scroll across where the screen is too narrow for them, and
  which Hide comments leaves out (`hidesComments`, #1589). Its
  state is `commentsView`: the video, the order, the threads read and
  their IDs, the next token, and `gen`, which each new list counts, so
  that a page asked for the track before, or in the other order, is
  dropped as it comes. The video's page is fetched as the page's answers
  are, by `videoPageKey`, which Track info shares; nothing is asked until
  the panel or the sheet's page shows, and a refresh, which answers the
  page anew, reads the comments again. The list is a `ui.List` whose
  rows are keyed by the comments' IDs: each comment, the replies of
  those open and their foot, and the list's foot. Once the last row shown
  (`ListState.Visible`) is within `commentsNear` rows of the end, the next
  page is asked for; its comments already read are dropped, and a page of
  none new ends the list. A page that fails shows why, with Try again,
  and waits. A comment's text is rich text of plain spans and links,
  never markup: its links open through `openWebPage`, and its times seek
  within the track's length (`seekLimit`). A long one shows
  `commentLines` lines, until Read more. Its age is `i18n`'s relative
  time of YouTube's words, read, in the app's language. Tests answer the
  page and the comments through `videoPageOf` and `commentsOf`.
