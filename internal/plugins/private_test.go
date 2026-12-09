package plugins

import "testing"

// TestPlayerPrivate reads, in the player's state, whether a private
// session keeps the plays out of the history (#662): a plugin that logs
// plays pauses too.
func TestPlayerPrivate(t *testing.T) {
	h := newTestHost(t)
	h.install("log", manifest("log"), map[string]string{"index.js": `
export default function activate(api) {
  api.commands.register({ id: "private", title: "Private", run: () => api.ui.toast("private " + api.player.state().private) });
}`})
	h.enable("log")
	h.wait("the command", func() bool { return len(h.Commands()) == 1 })
	h.Commands()[0].Run()
	h.wait("no session", func() bool { return h.ui.said("private false") })
	if err := h.a.SetPrivateSession(true); err != nil {
		t.Fatal(err)
	}
	h.Commands()[0].Run()
	h.wait("the session", func() bool { return h.ui.said("private true") })
}
