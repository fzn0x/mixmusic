package main

// Several queues (#674). Queues, in Up next's head beside Save and Clear,
// in the mini player's queue and on the phone's queue page, opens a menu
// of the queues, each with its name and its place ("12 of 240"), the
// active one checked: choosing one switches to it, paused on its track
// and position (internal/player's queues.go). New queue switches to an
// empty one, and Rename and Delete name a queue in their own submenus,
// which a menu's row has no room for. Play in a new queue, in the menus of
// tracks, albums, playlists and mixes, starts one with what it plays. The
// command palette has New queue, and a Switch queue for each queue but the
// active one.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queueTitle is how a queue is named: by what filled it, else by its
// current track, else as untitled.
func queueTitle(q player.QueueInfo) string {
	switch {
	case q.Name != "":
		return q.Name
	case q.Lead != "":
		return q.Lead
	}
	return locales.QueuesUntitled()
}

// queuePlaceOf is a queue's place in it, "12 of 240", or Empty.
func queuePlaceOf(q player.QueueInfo) string {
	if q.Count == 0 {
		return locales.QueuesEmpty()
	}
	return queuePlace(max(q.Index, 0), q.Count)
}

// activeQueueTitle is the title of the active queue.
func (s *shell) activeQueueTitle() string {
	for _, q := range s.st.QueueList() {
		if q.Active {
			return queueTitle(q)
		}
	}
	return ""
}

// queuesButton is Queues: it opens the menu of the queues.
func (s *shell) queuesButton(key string) {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Label(locales.QueuesButtonLabel()).Tooltip(locales.QueuesButtonLabel()).Style(style.Cursor(style.CursorPointer))
	b.Menu(s.queuesMenu)
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.QueuesButton())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
	})
}

// queuesMenu is the menu of Queues.
func (s *shell) queuesMenu(m *ui.Menu) {
	list := s.st.QueueList()
	for _, q := range list {
		m.Item(queueTitle(q)).ID("queue-" + q.ID).Checked(q.Active).Trailing(queuePlaceOf(q)).OnClick(func() {
			s.p.SwitchQueue(q.ID)
		})
	}
	m.Separator()
	m.Item(locales.QueuesNew()).OnClick(func() {
		s.p.NewQueue()
	})
	m.Separator()
	m.Submenu(locales.LibraryRenameItem(), func(m *ui.Menu) {
		for _, q := range list {
			m.Item(queueTitle(q)).ID("rename-" + q.ID).OnClick(func() {
				s.promptName(locales.QueuesRenameTitle(), locales.RailName(), q.Name, locales.LibraryRenameItem(), func(name string) {
					s.p.RenameQueue(q.ID, name)
				})
			})
		}
	})
	m.Submenu(locales.LibraryDeleteItem(), func(m *ui.Menu) {
		for _, q := range list {
			m.Item(queueTitle(q)).ID("delete-" + q.ID).Danger().Disabled(len(list) < 2).OnClick(func() {
				s.ask(locales.QueuesDeleteTitle(), locales.QueuesDeleteQuestion(queueTitle(q)), locales.LibraryDeleteItem(), func() {
					s.p.DeleteQueue(q.ID)
				})
			})
		}
	}).Disabled(len(list) < 2)
}

// queueCommands are the palette's commands of the queues: New queue, and
// Switch queue for each queue but the active one.
func (s *shell) queueCommands() []command {
	cmds := []command{{"queue.new", locales.QueuesNew(), "", locales.CmdGroupPlayback(), s.p.NewQueue}}
	for _, q := range s.st.QueueList() {
		if q.Active {
			continue
		}
		id := q.ID
		cmds = append(cmds, command{"queue.switch." + id, locales.QueuesSwitchTo(queueTitle(q)), "", locales.CmdGroupPlayback(),
			func() { s.p.SwitchQueue(id) }})
	}
	return cmds
}
