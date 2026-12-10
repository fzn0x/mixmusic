package plugins

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestPlayerPitch tells plugins the pitch the track plays at, in
// semitones from its own, as heard (#652).
func TestPlayerPitch(t *testing.T) {
	h := newTestHost(t)
	h.install("pitch", manifest("pitch"), map[string]string{"index.js": `
export default function activate(api) {
  api.commands.register({ id: "play", title: "Play", run: () => api.player.playTracks([
    { id: "yt:1", source: "youtube", title: "Strobe", artists: [{ name: "deadmau5" }], durationMs: 1000, artwork: [] },
  ], 0) });
  api.commands.register({ id: "pitch", title: "Pitch", run: () => api.ui.toast("at " + api.player.state().pitch) });
}`})
	h.enable("pitch")
	h.wait("the commands", func() bool { return len(h.Commands()) == 2 })
	h.Commands()[0].Run()
	h.Commands()[1].Run()
	h.wait("its own pitch", func() bool { return h.ui.said("at 0") })
	// The track takes the pitch of the services' settings as it loads,
	// and these keep its own: the pitch changes once it loaded.
	h.wait("the track to load", func() bool { return h.p.State().Source != nil })
	st := settings.Default()
	st.Pitch = -2.5
	h.p.SettingsChanged(st)
	for deadline := time.Now().Add(5 * time.Second); h.p.State().Pitch != -2.5; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the track doesn't play 2.5 semitones down")
		}
	}
	h.Commands()[1].Run()
	h.wait("2.5 semitones down", func() bool { return h.ui.said("at -2.5") })
}
