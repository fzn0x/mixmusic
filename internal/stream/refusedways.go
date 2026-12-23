package stream

import (
	"fmt"
	"time"
)

// YouTube refuses the audio of a stream now and then: its audio servers
// answer 403 or 410 (errExpired). Of one refusal, a new URL found the same
// way often plays, and fast. But YouTube also refuses a way's streams for
// a network or a while, and that way then finds another of the same kind,
// refused too (#1520). The direct route and yt-dlp's quick run ask as the
// same client, YouTube's visionOS app: once YouTube refused a video's
// streams they found twice, its stream is found by yt-dlp's full run
// first, which asks as its default clients, for refusalPass, and every
// video's while refusalsToPass videos' were refused so. The visionOS ways
// still look after the full run finds none, or takes fullFirstTimeout. A
// refusal of the full run's stream has its video found the visionOS ways
// first again. Without a JavaScript runtime, the full run asks as the
// visionOS app too: nothing is passed then (asksOtherClients).

const (
	// refusalPass is how long the refusals of streams the visionOS ways
	// found count, and have the full run look first.
	refusalPass = 10 * time.Minute
	// refusalsToPass is how many refusals of a video's streams the
	// visionOS ways found have the full run find it first, and of how many
	// videos', one each, every video.
	refusalsToPass = 2
	// maxRefusedWays bounds the videos a resolver keeps refusals of.
	maxRefusedWays = 256
)

// fullFirstTimeout bounds the full run that looks first, which leaves the
// rest of resolveTimeout to the visionOS ways, as quickTimeout leaves it
// to the full run. Tests shorten it.
var fullFirstTimeout = 40 * time.Second

// urlRefused is YouTube's audio servers refusing a stream's URL: its HTTP
// status, 403 or 410. It is errExpired, as the windows tell it.
type urlRefused int

func (e urlRefused) Error() string {
	return fmt.Sprintf("stream: YouTube refused the URL: HTTP %d", int(e))
}
func (e urlRefused) Is(target error) bool { return target == errExpired }

// asVisionOS reports whether route asks YouTube as its visionOS app.
func asVisionOS(route Route) bool { return route == RoutePlayerAPI || route == RouteQuick }

// wayRefused is the refusals of a video's streams: whether the visionOS
// ways had found the last, how many in a row they had found, and when.
type wayRefused struct {
	visionOS bool
	times    int
	at       time.Time
}

// Refused keeps that YouTube refused the audio of a stream of videoID
// that route found, for the next search of it to pass that way. Refusals
// of the account's streams have their own marks (Forget).
func (r *Resolver) Refused(videoID string, route Route) {
	if route != RoutePlayerAPI && route != RouteQuick && route != RouteFull {
		return
	}
	videoID, _ = SplitKey(videoID)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refusedWays == nil || len(r.refusedWays) >= maxRefusedWays {
		r.refusedWays = map[string]wayRefused{}
	}
	w := wayRefused{visionOS: asVisionOS(route), times: 1, at: time.Now()}
	if was, ok := r.refusedWays[videoID]; ok && was.visionOS && w.visionOS && time.Since(was.at) < refusalPass {
		w.times = was.times + 1
	}
	r.refusedWays[videoID] = w
}

// passesVisionOS reports whether the full run finds the stream of videoID
// first, as YouTube refused refusalsToPass the visionOS ways found of it,
// or one of as many videos each, less than refusalPass ago, but not when
// it refused the full run's of it since.
func (r *Resolver) passesVisionOS(videoID string) bool {
	videoID, _ = SplitKey(videoID)
	r.mu.Lock()
	defer r.mu.Unlock()
	refused := 0
	for id, w := range r.refusedWays {
		switch {
		case time.Since(w.at) >= refusalPass:
			delete(r.refusedWays, id)
		case w.visionOS:
			refused++
		}
	}
	if w, ok := r.refusedWays[videoID]; ok {
		if !w.visionOS {
			return false
		}
		if w.times >= refusalsToPass {
			return true
		}
	}
	return refused >= refusalsToPass
}
