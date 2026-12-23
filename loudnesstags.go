package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// loudnessTagsItem is a folder's menu item that writes MixMusic's
// measures of loudness into the songs of the folder of id, named name,
// whose tags tell none, as ReplayGain's tags, for other players and
// devices to level them too (#923): once the user says yes, beside the
// main thread, with a notice as it starts and as it ends.
func (s *shell) loudnessTagsItem(m *ui.Menu, id, name string) {
	s.loudnessTagsOf(m, name, func() int { return s.svc.LocalFiles.LoudnessTagsWanted(id) },
		func() (int, error) { return s.svc.LocalFiles.WriteLoudnessTags(id, nil) })
}

// albumLoudnessTagsItem is the same item in the menu of an album of the
// music on this computer: it writes the songs of the album of id, named
// name, with the album's own gain. Other albums have none, nor does the
// mini player, whose window is too small for the dialog.
func (s *shell) albumLoudnessTagsItem(m *ui.Menu, source media.Source, id, name string) {
	if s.mini.win != nil || source != media.SourceFile || id == "" {
		return
	}
	s.loudnessTagsOf(m, name, func() int { return s.svc.LocalFiles.LoudnessTagsWantedOfAlbum(id) },
		func() (int, error) { return s.svc.LocalFiles.WriteAlbumLoudnessTags(id, nil) })
}

// loudnessTagsOf is the item of either menu: wanted counts the songs it
// writes, write writes them.
func (s *shell) loudnessTagsOf(m *ui.Menu, name string, wanted func() int, write func() (int, error)) {
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !m.Item(locales.LoudnessTagsWrite()).Chosen() {
		return
	}
	n := wanted()
	if n == 0 {
		s.notes = append(s.notes, notice(locales.LoudnessTagsNone(name)))
		return
	}
	s.ask(locales.LoudnessTagsTitle(), locales.LoudnessTagsAsk(n, name), locales.LoudnessTagsButton(), func() {
		s.notes = append(s.notes, notice(locales.LoudnessTagsWriting(n, name)))
		go func() {
			done, err := write()
			s.update(func() {
				switch {
				case err != nil && done > 0:
					s.notes = append(s.notes, notice(locales.LocalTagsSavedSome(done, n, sentenceOf(errorText(err)))))
				case err != nil:
					s.notes = append(s.notes, noticeOf(err))
				default:
					s.notes = append(s.notes, notice(locales.LoudnessTagsWritten(done, name)))
				}
			})
		}()
	})
}
