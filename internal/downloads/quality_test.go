package downloads

import (
	"context"
	"io"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// qualityFetcher is the fake YouTube that keeps the quality each video
// was fetched in.
type qualityFetcher struct {
	*fetcher
	mu sync.Mutex
	in map[string]stream.Quality
}

func (f *qualityFetcher) Download(ctx context.Context, video string, resume func(s stream.Stream) (int64, error), w io.Writer, progress func(done, size int64)) (stream.Stream, error) {
	q, _ := stream.QualityIn(ctx)
	f.mu.Lock()
	f.in[video] = q
	f.mu.Unlock()
	return f.fetcher.Download(ctx, video, resume, w, progress)
}

func (f *qualityFetcher) quality(video string) stream.Quality {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.in[video]
}

// TestDownloadsInTheirQuality fetches each download in the quality it was
// added with (#550), whatever the others were.
func TestDownloadsInTheirQuality(t *testing.T) {
	f := &qualityFetcher{fetcher: &fetcher{}, in: map[string]stream.Quality{}}
	m := open(t, t.TempDir(), Options{Fetcher: f})
	m.Add([]media.Track{yt("aaaaaaaaaaa", "Saver")}, "saver")
	m.Add([]media.Track{yt("bbbbbbbbbbb", "Best")}, "best")
	m.Add([]media.Track{yt("ccccccccccc", "Before")}, "")
	m.Start()
	until(t, "the downloads", func() bool { return m.Status().Tracks == 3 })
	for video, want := range map[string]stream.Quality{"aaaaaaaaaaa": stream.QualitySaver, "bbbbbbbbbbb": stream.QualityBest,
		"ccccccccccc": stream.QualityBest} {
		if got := f.quality(video); got != want {
			t.Errorf("%s was fetched in %q, not %q", video, got, want)
		}
	}
}
