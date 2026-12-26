package settings

import "testing"

// TestDownloadQuality follows playback's quality at first, keeps a choice
// of its own, and takes a quality it doesn't know for following playback.
func TestDownloadQuality(t *testing.T) {
	s := Default()
	if s.DownloadQuality != DownloadFollow || s.DownloadsIn() != QualityBest {
		t.Errorf("a new install downloads in %q, at %q", s.DownloadQuality, s.DownloadsIn())
	}
	s.Quality = QualitySaver
	if s.DownloadsIn() != QualitySaver {
		t.Error("downloads that follow playback don't take data saver")
	}
	s.Quality = QualityNormal
	if s.DownloadsIn() != QualityNormal {
		t.Errorf("following Normal, the downloads take %q", s.DownloadsIn())
	}
	s.DownloadQuality = DownloadBest
	if got := s.Clean().DownloadsIn(); got != QualityBest {
		t.Errorf("Best downloads at %q under data saver", got)
	}
	s.Quality, s.DownloadQuality = QualityBest, DownloadSaver
	if got := s.Clean().DownloadsIn(); got != QualitySaver {
		t.Errorf("Data saver downloads at %q", got)
	}
	s.DownloadQuality = DownloadNormal
	if got := s.Clean().DownloadsIn(); got != QualityNormal {
		t.Errorf("Normal downloads at %q while playback streams the best", got)
	}
	if s, err := Decode([]byte(`{"downloadQuality": "lossless"}`)); err != nil || s.DownloadQuality != DownloadFollow {
		t.Errorf("an unknown quality came out as %q: %v", s.DownloadQuality, err)
	}
	if s, err := Decode([]byte(`{"downloadOnMetered": true}`)); err != nil || s.DownloadQuality != DownloadFollow {
		t.Errorf("settings of before download in %q: %v", s.DownloadQuality, err)
	}
}

// TestExportLayout writes to one folder at first, and in place of a
// layout it doesn't know.
func TestExportLayout(t *testing.T) {
	if l := Default().ExportLayout; l != ExportOneFolder {
		t.Errorf("a new install exports by %q", l)
	}
	for _, l := range ExportLayouts {
		s := Default()
		s.ExportLayout = l
		if got := s.Clean().ExportLayout; got != l {
			t.Errorf("%q came out as %q", l, got)
		}
	}
	if s, err := Decode([]byte(`{"exportLayout": "genre"}`)); err != nil || s.ExportLayout != ExportOneFolder {
		t.Errorf("an unknown layout came out as %q: %v", s.ExportLayout, err)
	}
}

// TestFetchAhead fetches the next track alone at first, as before, keeps
// from 1 to MaxFetchAhead, and doesn't fetch ahead on metered connections
// until allowed.
func TestFetchAhead(t *testing.T) {
	s := Default()
	if s.FetchAhead != 1 || s.FetchAheadOnMetered {
		t.Errorf("a new install fetches %d ahead, on metered connections %v", s.FetchAhead, s.FetchAheadOnMetered)
	}
	for in, want := range map[int]int{-3: 1, 0: 1, 1: 1, 7: 7, 10: 10, 11: 10, 500: 10} {
		s.FetchAhead = in
		if got := s.Clean().FetchAhead; got != want {
			t.Errorf("%d tracks ahead came out as %d, not %d", in, got, want)
		}
	}
	if s, err := Decode([]byte(`{"cacheSizeMb": 512}`)); err != nil || s.FetchAhead != 1 {
		t.Errorf("settings of before fetch %d ahead: %v", s.FetchAhead, err)
	}
}

// TestExportLRC writes no .lrc files beside exports until asked (#679),
// and keeps the choice.
func TestExportLRC(t *testing.T) {
	if Default().ExportLRC {
		t.Error("a new install writes .lrc files")
	}
	s, err := Decode([]byte(`{"exportLrc": true}`))
	if err != nil || !s.ExportLRC || !s.Clean().ExportLRC {
		t.Errorf("exportLrc true came out as %v: %v", s.ExportLRC, err)
	}
}
