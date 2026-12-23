package main

// Settings › About › Memory use (#384): Record memory use, which is off at
// each start, and while it's on, Save a heap profile. internal/app's
// memory.go keeps them in the logs folder.

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("about", 15, (*shell).memorySettings) }

// memorySettings record how MixMusic uses its memory, for a report of a
// problem: Settings › About › Memory use.
func (s *shell) memorySettings() {
	sys := s.svc.System
	s.group(locales.MemoryUse(), func() {
		on := sys.RecordingMemory()
		s.row(locales.MemoryRecordTitle(), deviceWords(locales.MemoryRecordAbout, locales.MemoryRecordAboutDevice), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&on).Label(locales.MemoryRecordTitle()).Changed() {
				if err := sys.RecordMemory(on); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			}
		}, "memory ram heap profile leak usage report problem")
		if !sys.RecordingMemory() {
			// Recording stops at the next start, or by the switch, but a
			// report still asks a phone for the memory.log it left, which
			// its folder keeps out of reach (#1418).
			if !opensFolders() {
				s.row(locales.MemorySaveLogTitle(), locales.MemorySaveLogAbout(), func() {
					s.button("memory-save-left-log", locales.MemorySaveLog(), false).OnClick(func() {
						s.saveLogCopy("memory.log")
					})
				}, "memory log save report")
			}
			return
		}
		s.row(locales.MemoryHeapTitle(), deviceWords(locales.MemoryHeapAbout, locales.MemoryHeapAboutDevice), func() {
			s.button("heap-profile", locales.MemorySaveHeap(), false).OnClick(func() {
				s.saveHeapProfile()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if opensFolders() && s.button("memory-logs", locales.MemoryOpenLogs(), false).Clicked() {
				if err := sys.OpenLogsFolder(); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			}
			// A phone's logs folder can't be opened: the log goes to the
			// system's save picker instead (#1287).
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !opensFolders() && s.button("memory-save-log", locales.MemorySaveLog(), false).Clicked() {
				s.saveLogCopy("memory.log")
			}
		}, "memory heap profile pprof")
	})
}

// saveHeapProfile saves a profile of the Go heap in the logs folder,
// beside the main thread, and tells its name in a toast. On a phone it then
// hands the profile to the system's save picker, as the folder is out of
// reach (#1287).
func (s *shell) saveHeapProfile() {
	go func() {
		name, err := s.svc.System.SaveHeapProfile()
		if err == nil && !opensFolders() {
			_, err = s.svc.System.SaveLogCopy(name)
			name = ""
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			if name != "" {
				s.notes = append(s.notes, notice(locales.MemorySaved(name)))
			}
		})
	}()
}

// saveLogCopy hands a file of the logs folder to the system's save picker,
// beside the main thread. A toast tells only a failure: the picker is the
// answer to a save.
func (s *shell) saveLogCopy(name string) {
	go func() {
		_, err := s.svc.System.SaveLogCopy(name)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}()
}
