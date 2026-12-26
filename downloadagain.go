package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Songs downloaded, again in the quality the settings now ask for (#1618):
// one from its menu, all of them from Library › Downloads. Each plays from the
// copy it has until the new one is whole.

// qualityWord is the name of a quality alone, as qualityName has it.
func qualityWord(q settings.Quality) string {
	switch q {
	case settings.QualitySaver:
		return locales.AudioQualitySaver()
	case settings.QualityNormal:
		return locales.AudioQualityNormal()
	}
	return locales.AudioQualityHigh()
}

// againItems are the items of the menu of t, downloaded, that download it
// again, or have it keep the copy it has while that goes on, or failed.
func (s *shell) againItems(m *ui.Menu, t media.Track) {
	st, again := s.kept.Again(t.ID)
	if !again {
		if q, ok := s.svc.Downloads.AgainIn(t); ok {
			m.Item(locales.DownloadsAgainIn(qualityWord(q))).OnClick(func() { s.downloadAgain(q, []media.Track{t}) })
		}
		return
	}
	if st.Kind == downloads.Failed {
		m.Item(locales.DownloadsMenuRetry()).OnClick(func() { s.svc.Downloads.Retry(t.ID) })
	}
	m.Item(locales.DownloadsMenuCancel()).OnClick(func() { s.svc.Downloads.KeepAsIs(t.ID) })
}

// againLink is the link that downloads again every song the settings' quality
// changes, once the user saw how much that takes; no link while there is none.
func (s *shell) againLink() {
	offer := s.svc.Downloads.AgainOffer()
	n := len(offer.Tracks)
	if n == 0 {
		return
	}
	label := locales.DownloadsAgainAll(n, qualityWord(offer.Quality))
	s.link("downloads-again", label, func() {
		s.ask(label, locales.DownloadsAgainQuestion(byteSize(offer.Size), byteSize(offer.Now)), locales.DownloadsConfirmOK(),
			func() { s.downloadAgain(offer.Quality, offer.Tracks) })
	})
}

// downloadAgain downloads tracks again in the quality q, and tells so.
func (s *shell) downloadAgain(q settings.Quality, tracks []media.Track) {
	switch n := s.svc.Downloads.Again(q, tracks); {
	case n == 1 && len(tracks) == 1:
		s.tell(notice(locales.DownloadsStartingTrack(tracks[0].Title)))
	case n > 0:
		s.tell(notice(locales.DownloadsStarting(n)))
	}
}

// keptQuality names the quality of the download of t, as a row has room for
// it: "" when it isn't known. Track info tells its bitrate too.
func (s *shell) keptQuality(t media.Track) string {
	k, _ := s.kept.Lookup(t.ID)
	if q := k.Quality(); q != "" {
		return qualityWord(settings.Quality(q))
	}
	return ""
}
