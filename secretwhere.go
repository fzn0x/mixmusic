package main

import (
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// secretWhere is the phrase that says where this system keeps sign-ins,
// tokens and keys, as "in the macOS Keychain": the texts of Settings put
// it where they say they are kept, so none promises a store the system
// doesn't have.
func secretWhere() string { return locales.SecretWhere(app.SecretWhere()) }

// passwordPrompt is what the texts that may tell of macOS's password
// prompt select on.
func passwordPrompt() string { return app.MacPasswordPrompt() }
