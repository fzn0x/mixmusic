package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// loudnessTagsItem is a folder's menu item that writes MixMusic's
// measures of loudness into the songs of the folder of id, named name,
// whose tags tell none, as ReplayGain's tags, for other players and
// devices to level them too (#923): once the user says yes, beside the
// main thread, with a notice as it starts and as it ends.
func (s *shell) loudnessTagsItem(m *ui.Menu, id, name string) {
	if !m.Item(locales.LoudnessTagsWrite()).Chosen() {
		return
	}
	n := s.svc.LocalFiles.LoudnessTagsWanted(id)
	if n == 0 {
		s.notes = append(s.notes, notice(locales.LoudnessTagsNone(name)))
		return
	}
	s.ask(locales.LoudnessTagsTitle(), locales.LoudnessTagsAsk(n, name), locales.LoudnessTagsButton(), func() {
		s.notes = append(s.notes, notice(locales.LoudnessTagsWriting(n, name)))
		go func() {
			done, err := s.svc.LocalFiles.WriteLoudnessTags(id, nil)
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
