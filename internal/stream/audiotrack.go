package stream

// Audio tracks (#663): some videos, podcasts and long ones more than
// songs, carry several audio tracks: the original, dubs, some made by
// YouTube itself, and audio descriptions. The resolver finds the audio of
// an audio key: a video's ID, for its original audio, as every stream was
// found before, or its ID and a track's or a language's, for the track
// that answers it best (trackMatch), else the original. Each track is a
// stream of its own, which the proxy serves, the cache keeps and the
// downloads hold by the audio key of the track that plays (Stream.Track).

import (
	"regexp"
	"slices"
	"strings"
)

// TrackKind is what an audio track of a video is.
type TrackKind string

const (
	// TrackOriginal is the video's original audio, as YouTube names it, or
	// else the track YouTube plays by default.
	TrackOriginal TrackKind = "original"
	// TrackDubbed is a dub its channel made, or one YouTube's route doesn't
	// tell apart from YouTube's own: yt-dlp's quick run doesn't.
	TrackDubbed TrackKind = "dubbed"
	// TrackAutoDubbed is a dub YouTube made itself, with its automatic
	// dubbing.
	TrackAutoDubbed TrackKind = "auto-dubbed"
	// TrackDescription is an audio description: the original, with what
	// shows told aloud.
	TrackDescription TrackKind = "description"
)

// AudioTrack is one of the audio tracks of a video that has several.
type AudioTrack struct {
	// ID tells the track apart from the video's others: the language of
	// YouTube's ID of it, as "es" of "es.3", "en-US" or "zh-Hans", as
	// yt-dlp tells a format's language too, with "-desc" after it for an
	// audio description.
	ID   string
	Kind TrackKind
	// Name is YouTube's name of it, in English, which MixMusic asks in:
	// "Spanish (US)", or "English (US) original".
	Name string
}

// Language returns the code of the track's language: its ID without the
// "-desc" of an audio description.
func (t AudioTrack) Language() string { return strings.TrimSuffix(t.ID, descSuffix) }

// descSuffix ends the ID of an audio description, as yt-dlp's language of
// one does.
const descSuffix = "-desc"

// trackRe matches an audio track's ID, or a language asked for: a code of
// two or three letters, then its region, script or "desc".
var trackRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8}){0,3}$`)

// ValidTrack reports whether id can be an audio track's ID, or a language
// asked for, in an audio key.
func ValidTrack(id string) bool { return trackRe.MatchString(id) }

// AudioKey is the name a video's audio is found, served and kept by in
// track, an audio track's ID or a language: the video's ID for "", its
// original audio, else the two joined by a dot, as "0e3GPea1Tyg.es". The
// 5.1 audio and the AAC beside a track's are kept by SurroundKey and
// AACKey of its key.
func AudioKey(videoID, track string) string {
	if track == "" {
		return videoID
	}
	return videoID + "." + track
}

// SplitKey returns the video ID and the track of an audio key, "" for its
// original audio. A video's ID holds no dot.
func SplitKey(key string) (videoID, track string) {
	videoID, track, _ = strings.Cut(key, ".")
	return videoID, track
}

// ValidKey reports whether key is an audio key: a video's ID, or that and
// a track.
func ValidKey(key string) bool {
	videoID, track, dotted := strings.Cut(key, ".")
	return ValidVideoID(videoID) && (!dotted || ValidTrack(track))
}

// keyOf is the audio key of s, a stream found of the video of key: of the
// video, when s is its original audio, else of the track s is of. Asked
// for in a language, the key of what plays tells the very track.
func keyOf(key string, s Stream) string {
	videoID, _ := SplitKey(key)
	return AudioKey(videoID, s.Track)
}

// trackMatch ranks how well the audio track id answers want, a track's ID
// or a language asked for: 2 when it is that track, 1 when it is in want's
// language, whatever its region or script, as en-US and en-GB are in
// English, and no audio description, which never counts as a language's
// track; else 0.
func trackMatch(want, id string) int {
	switch {
	case want == "" || id == "":
		return 0
	case strings.EqualFold(want, id):
		return 2
	case !strings.HasSuffix(id, descSuffix) && BaseLanguage(want) == BaseLanguage(id):
		return 1
	}
	return 0
}

// BaseLanguage returns the language of a code, without its region or
// script, as "es" of "es-419", in lower case, with ISO 639-1's code in
// place of the old ones YouTube still uses for a few: "iw" for Hebrew,
// whose code is "he", among them.
func BaseLanguage(code string) string {
	base, _, _ := strings.Cut(strings.ToLower(code), "-")
	if c, ok := oldCodes[base]; ok {
		return c
	}
	return base
}

// oldCodes are the codes YouTube, or yt-dlp, gives a few languages, with
// the one of ISO 639-1 the settings ask for: Filipino is under Tagalog's,
// as Translate lyrics has it.
var oldCodes = map[string]string{"iw": "he", "in": "id", "ji": "yi", "jw": "jv", "fil": "tl", "nb": "no"}

// sortTracks puts a video's original track first, the others after it as
// they were listed.
func sortTracks(tracks []AudioTrack) []AudioTrack {
	slices.SortStableFunc(tracks, func(a, b AudioTrack) int {
		switch {
		case a.Kind == TrackOriginal && b.Kind != TrackOriginal:
			return -1
		case b.Kind == TrackOriginal && a.Kind != TrackOriginal:
			return 1
		}
		return 0
	})
	return tracks
}
