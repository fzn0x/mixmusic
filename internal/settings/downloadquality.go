package settings

// DownloadQuality is the quality the downloads are asked in (#550).
type DownloadQuality string

const (
	// DownloadFollow asks for them in the quality playback streams in,
	// Quality.
	DownloadFollow DownloadQuality = "follow"
	// DownloadBest asks for the best audio, whatever playback streams:
	// YouTube Music Premium's, of about 256 kbit/s, while AudioAsAccount
	// asks as a Premium account.
	DownloadBest DownloadQuality = "best"
	// DownloadNormal asks for the best YouTube Music gives everyone, of about
	// 130 kbit/s (#1618).
	DownloadNormal DownloadQuality = "normal"
	// DownloadSaver asks for data saver's smaller audio.
	DownloadSaver DownloadQuality = "saver"
)

// clean is q, or DownloadFollow in place of a quality it doesn't know.
func (q DownloadQuality) clean() DownloadQuality {
	switch q {
	case DownloadBest, DownloadNormal, DownloadSaver:
		return q
	}
	return DownloadFollow
}

// DownloadsIn is the quality the downloads asked for now take under the
// settings s: Quality's while DownloadQuality follows playback.
func (s Settings) DownloadsIn() Quality {
	switch s.DownloadQuality {
	case DownloadBest:
		return QualityBest
	case DownloadNormal:
		return QualityNormal
	case DownloadSaver:
		return QualitySaver
	}
	if s.Quality == QualityNormal || s.Quality == QualitySaver {
		return s.Quality
	}
	return QualityBest
}
