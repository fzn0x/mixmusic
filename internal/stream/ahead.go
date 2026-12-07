package stream

import "io"

// Ahead returns a reader of what the source downloaded of the audio so
// far, more as it comes, apart from the source's own reads: a read of a
// byte that hasn't come fails with ErrNotDownloaded, rather than move the
// download there, as Downloaded's does. The engine reads ahead in a
// silence with it, to find whether it lasts to the end of the track
// (audio.Ahead, #552).
func (s *Source) Ahead() (io.ReadSeekCloser, error) { return &downloaded{s: s}, nil }
