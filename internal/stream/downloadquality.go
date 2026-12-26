package stream

// The quality of a download (#550): Download fetches the audio of a video
// in the quality its context carries, which a download asked in another
// quality than playback streams in gives it, as each download keeps the
// quality it was added with. Its stream is found apart from playback's,
// which the resolver keeps for the quality it streams in. Its format is the
// resolver's (SetFormat).

import "context"

// qualityKey is the key of the quality a context carries.
type qualityKey struct{}

// InQuality returns ctx carrying q, the quality Download fetches in: a
// quality it doesn't know, or none, fetches in the resolver's.
func InQuality(ctx context.Context, q Quality) context.Context {
	return context.WithValue(ctx, qualityKey{}, q)
}

// QualityIn is the quality ctx carries, if it carries one Download knows.
func QualityIn(ctx context.Context) (Quality, bool) {
	q, ok := ctx.Value(qualityKey{}).(Quality)
	if _, known := formats[q]; !ok || !known {
		return "", false
	}
	return q, true
}

// resolveIn is resolveStereo in the quality ctx carries, when it's another
// than the resolver's: found for the download alone, as the resolver
// keeps what it finds for playback's quality.
func (r *Resolver) resolveIn(ctx context.Context, videoID string) (Stream, error) {
	q, ok := QualityIn(ctx)
	if !ok || q == r.Quality() {
		return r.resolveStereo(ctx, videoID)
	}
	if !ValidKey(videoID) {
		return Stream{}, ErrBadVideoID
	}
	ctx, cancel := context.WithTimeout(inFormat(ctx, r.Format()), resolveTimeout)
	defer cancel()
	s, err := r.resolve(ctx, videoID, q)
	// What YouTube's TV app tells of 5.1 audio later is no part of a
	// download.
	s.later = nil
	return s, err
}
