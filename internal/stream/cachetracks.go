package stream

import (
	"os"
	"strings"
)

// FindTrack returns the audio key of the audio of a video the cache holds
// in the audio track that answers want, a track or a language, best
// (trackMatch), of the tracks other than its original, which the cache
// keeps by the video's ID (#663): false when it holds none. It reads the
// cache's folder, as a track asked for in a language may be one of a
// region, as "es-US", which its name tells only there.
func (c *Cache) FindTrack(videoID, want string) (string, bool) {
	dir := c.Folder()
	if dir == "" || want == "" || !ValidVideoID(videoID) || c.awayAt(dir) {
		return "", false
	}
	if c.Has(AudioKey(videoID, want)) {
		return AudioKey(videoID, want), true
	}
	f, err := os.Open(dir)
	if err != nil {
		return "", false
	}
	names, _ := f.Readdirnames(-1)
	f.Close()
	best, rank := "", 0
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, videoID+".")
		if !ok || !isCacheFile(name) {
			continue
		}
		track := rest
		for _, ext := range extensions {
			track = strings.TrimSuffix(track, ext)
		}
		// The 5.1 audio and the AAC of a track, "es.5.1" and "es.aac", are
		// of no track's ID.
		if !ValidTrack(track) {
			continue
		}
		if r := trackMatch(want, track); r > rank || r == rank && r > 0 && track < best {
			best, rank = track, r
		}
	}
	if rank == 0 {
		return "", false
	}
	return AudioKey(videoID, best), true
}
