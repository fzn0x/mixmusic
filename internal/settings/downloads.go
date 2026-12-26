package settings

import (
	"path/filepath"
	"strings"
)

// Downloads is where the downloads are kept, and when they download.
type Downloads struct {
	// DownloadsFolder is where the downloads are kept, an absolute path;
	// "" is the default folder of the system.
	DownloadsFolder string `json:"downloadsFolder"`
	// DownloadOnMetered lets downloads go on over a metered connection, as
	// a phone's hotspot: they wait without it.
	DownloadOnMetered bool `json:"downloadOnMetered"`
	// DownloadQuality is the quality the downloads are asked in: as
	// playback streams, at first, or always the best, Normal's or data
	// saver's (#550, #1618). Each download keeps the quality it was asked in.
	DownloadQuality DownloadQuality `json:"downloadQuality"`
	// DownloadAdded downloads the tracks added to a playlist, an album, a
	// mix or the liked songs downloaded: a song liked, or added to a mix,
	// at once, the others as their page shows them. Off, the page offers
	// them.
	DownloadAdded bool `json:"downloadAdded"`
	// DownloadLiked downloads every song liked from now on, even when the
	// liked songs aren't downloaded: off at first. The songs liked before
	// stay as they are.
	DownloadLiked bool `json:"downloadLiked"`
	// CheckDownloadedLists has MixMusic read each playlist, album and mix
	// downloaded every 12 hours while it runs, and once at start when a
	// check is due, to find the tracks added to it since (#677): off at
	// first, as it asks YouTube Music and Spotify for each of them. It
	// needs DownloadAdded: with that off, the page offers what was found.
	CheckDownloadedLists bool `json:"checkDownloadedLists"`
	// DeletePlayedEpisodes removes a downloaded podcast episode once it
	// counts as played, as heard to its end, or marked so (#683). Off at
	// first: downloads stay until the user removes them.
	DeletePlayedEpisodes bool `json:"deletePlayedEpisodes"`
	// ExportLayout is how an export lays its copies out in the folder
	// chosen: in that folder alone, at first, or in folders by artist, by
	// artist and album, or by playlist (#550).
	ExportLayout ExportLayout `json:"exportLayout"`
	// ExportLRC writes beside each copy an export makes of a download a
	// .lrc file of its lyrics, of the copy's own name, for apps and
	// devices that read only such files: off at first (#679). The lyrics
	// go in the copy's tags either way.
	ExportLRC bool `json:"exportLrc"`
}

// defaultDownloads is when a new install downloads.
func defaultDownloads() Downloads {
	var d Downloads
	d.DownloadAdded = true
	d.DownloadQuality = DownloadFollow
	d.ExportLayout = ExportOneFolder
	return d
}

// clean is d with its folder cleaned, or the default one in place of a
// relative one, which would follow the working directory, and the
// defaults in place of a quality or a layout it doesn't know.
func (d Downloads) clean() Downloads {
	d.DownloadQuality = d.DownloadQuality.clean()
	d.ExportLayout = d.ExportLayout.clean()
	if d.DownloadsFolder = strings.TrimSpace(d.DownloadsFolder); d.DownloadsFolder != "" {
		if filepath.IsAbs(d.DownloadsFolder) {
			d.DownloadsFolder = filepath.Clean(d.DownloadsFolder)
		} else {
			d.DownloadsFolder = ""
		}
	}
	return d
}
