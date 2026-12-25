package app

import (
	"log"
	"os"

	"github.com/fzn0x/mixmusic/internal/portal"
)

// nameApp gives GLib the app's ID: a variable for tests.
var nameApp = portal.NameApp

// nameFlatpak gives GLib the ID of the Flatpak MixMusic runs in, before
// the first web view: WebKitGTK has the Flatpak portal start the process
// of a page, which gets a name on the accessibility bus made from the ID
// of GLib's application, or from one WebKitGTK makes up when there is
// none, as MyGo makes none. Since Flatpak 1.16, the portal refuses names
// that don't start with the Flatpak's ID, and WebKitGTK ends the whole app
// when the process doesn't start (#1726).
func nameFlatpak() {
	id := os.Getenv("FLATPAK_ID")
	if !inFlatpak() || id == "" {
		return
	}
	if err := nameApp(id); err != nil {
		log.Printf("mixmusic: naming the app to GLib: %v", err)
	}
}
