package player

import "context"

// playNowKey marks the context of Prepare and PrepareStream of the track
// that plays now, as the user chose it or the queue moved on to it, from
// that of a track found ahead, which no one waits for (#955).
type playNowKey struct{}

// PlayingNow returns ctx, marked as of the track that plays now, as the
// player marks its Prepare's.
func PlayingNow(ctx context.Context) context.Context {
	return context.WithValue(ctx, playNowKey{}, true)
}

// PlaysNow reports whether ctx, of Prepare or PrepareStream, is of the
// track that plays now: one found as the user's account may start with
// the stream found signed out then, which comes in a fraction of the time.
func PlaysNow(ctx context.Context) bool {
	now, _ := ctx.Value(playNowKey{}).(bool)
	return now
}
