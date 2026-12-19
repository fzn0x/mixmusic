package library

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Stations returns the radio stations the user saved, the last saved first
// (#924). The library keeps what the user saved of a station, and nothing
// of the directory it came from.
func (l *Library) Stations() []media.Station { return orEmpty(l.file.Get().Stations) }

// SavedStation reports whether the station id is saved.
func (l *Library) SavedStation(id string) bool {
	return slices.ContainsFunc(l.file.Get().Stations, func(s media.Station) bool { return s.ID == id })
}

// Station returns the saved station id.
func (l *Library) Station(id string) (media.Station, bool) {
	for _, s := range l.file.Get().Stations {
		if s.ID == id {
			return s, true
		}
	}
	return media.Station{}, false
}

// SetStationSaved saves a station, or takes it out, with its pin. A
// station saved again moves first, with what is known of it now.
func (l *Library) SetStationSaved(st media.Station, saved bool) error {
	err := l.file.Update(func(d *Data) error {
		d.Stations = slices.DeleteFunc(d.Stations, func(x media.Station) bool { return x.ID == st.ID })
		if saved {
			d.Stations = slices.Insert(d.Stations, 0, st)
		} else {
			d.Pins = slices.DeleteFunc(d.Pins, func(x Mark) bool { return x.ID == st.ID })
		}
		return nil
	})
	l.indexMarks()
	return err
}
