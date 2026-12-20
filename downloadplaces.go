package main

// Where an Android phone, tablet or TV keeps the downloads (#1440): its own
// storage or an SD card, a choice in Settings › Playback › Downloads while
// a card is in, or holds them. iPhones, iPads and computers have none: a
// computer's downloads take any folder (Folder).

import (
	"context"
	"errors"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/locales"
)

// downloadPlaceRow shows where the downloads are kept, with the room each
// place has, to move them: no row without a card.
func (s *shell) downloadPlaceRow(c *ui.Context, st downloads.Status) {
	places := s.svc.Downloads.Places()
	if len(places) == 0 {
		return
	}
	labels := make([]string, len(places))
	chosen, away := "", false
	for i, p := range places {
		labels[i] = placeLabel(p)
		if p.Here {
			chosen = labels[i]
		}
		away = away || p.Away
	}
	was := chosen
	title := locales.DownloadSettingsPlace()
	s.row(c, title, locales.DownloadSettingsPlaceDesc(), func() {
		if s.selectOf(c.Key("download-place"), &chosen, labels).Width(240).Label(title).Disabled(s.movingDownloads || s.cache.moving).Changed() && chosen != was {
			i := slices.Index(labels, chosen)
			if i >= 0 && !places[i].Away {
				s.askMovePlace(places[i], st, away)
			}
		}
	}, "sd card usb drive storage space free move")
}

// placeLabel is how the choice of p reads: its name, as Android gives a
// card's, and its room.
func placeLabel(p app.DownloadPlace) string {
	if p.Away {
		return locales.DownloadSettingsPlaceAway()
	}
	name := p.Card
	if name == "" {
		name = locales.DownloadSettingsPlaceDevice()
	}
	if p.Free < 0 {
		return name
	}
	return locales.DownloadSettingsPlaceFree(name, byteSize(p.Free))
}

// askMovePlace asks before the downloads move to p, when there are some
// to move, or when they leave a card that isn't in, whose downloads stay
// on it.
func (s *shell) askMovePlace(p app.DownloadPlace, st downloads.Status, leaving bool) {
	tracks, size := st.Tracks, st.Bytes
	if s.set.CacheWithDownloads {
		use := s.svc.System.CacheUsage()
		tracks += use.Tracks
		size += use.Bytes
	}
	move := func() { s.movePlace(p) }
	switch {
	case leaving:
		s.ask(locales.DownloadsMoveTitle(), locales.DownloadsLeaveCardQuestion(), locales.DownloadsMove(), move)
	case tracks == 0 && st.Waiting == 0:
		move()
	case p.Card == "":
		s.ask(locales.DownloadsMoveTitle(), locales.DownloadsMoveToDeviceQuestion(byteSize(size)), locales.DownloadsMove(), move)
	default:
		s.ask(locales.DownloadsMoveTitle(), locales.DownloadsMoveToCardQuestion(byteSize(size), p.Card), locales.DownloadsMove(), move)
	}
}

// movePlace moves the downloads to p, showing how far they came, and
// keeps their folder in the settings once moved, on the main thread, as
// moveDownloads does.
func (s *shell) movePlace(p app.DownloadPlace) {
	s.movingDownloads, s.moveDone, s.moveTotal = true, 0, 0
	go func() {
		got, err := s.svc.Downloads.MoveTo(context.Background(), p, func(done, total int64) {
			s.update(func() { s.moveDone, s.moveTotal = done, total })
		})
		s.update(func() {
			s.movingDownloads = false
			if err != nil {
				s.notes = append(s.notes, noticeOf(errors.New(locales.DownloadsMoveFailed(downloadMoveError(err)))))
				return
			}
			s.set.DownloadsFolder = got
			s.save()
			msg := locales.DownloadsMovedToDevice()
			if p.Card != "" {
				msg = locales.DownloadsMovedToCard(p.Card)
			}
			s.notes = append(s.notes, notice(msg))
		})
	}()
}
