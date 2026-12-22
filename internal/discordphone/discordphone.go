// Package discordphone shows what MixMusic plays on the user's Discord
// profile from a phone or a tablet (#1151), as a native module of
// MixMusic's own over Discord's Social SDK, where package discord does it
// on a computer over the Discord app's IPC.
//
// Android's implementation is in kotlin/, with a small C shim over the
// SDK's C API, which only builds that have the SDK take: Discord's terms
// let the SDK ship inside the app, not in the repository, so a build takes
// it where MIXMUSIC_DISCORD_SDK names an unzipped copy
// (kotlin/build.gradle.kts). Elsewhere, and in the TV build, NewPresence
// returns errors.ErrUnsupported, and a phone shows no Discord rows and
// tells Discord nothing.
//
// iOS's is in swift/, a Swift package that takes the SDK's xcframework, and
// a small C++ shim over its C API, where MIXMUSIC_DISCORD_SDK names the
// SDK and DISCORD_APP_ID the application as the build runs
// (swift/Package.swift). There the SDK sets a status only for a Discord
// account the user linked (Account), over Discord's gateway, as the
// application the build names in its URL scheme. Elsewhere NewPresence and
// NewAccount return errors.ErrUnsupported too, but under go test on Linux,
// where MyGo counts a module with Swift as one it may build and load, as
// on macOS: there they say its Swift isn't built.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, discordphone_native.go and the files named .mygo.,
// which mygo build and mygo dev make again. AGENTS.md says how to change the
// module.
package discordphone

import (
	"context"

	"github.com/egoist/mygo/native"
)

// Presence is the user's Discord status, which the Social SDK sets
// through the Discord app on the device: on Android from Social SDK 1.10,
// with no sign-in of MixMusic's, while the Discord app is installed and
// signed in. On iOS it sets it over Discord's gateway, as the Discord
// account linked (Account). Make it once, and keep it while a status
// shows. NewPresence makes it at once, connecting to nothing: a phone's
// Settings ask for one as they draw, to know whether the build has the
// module, and close it.
//
//mygo:native
type Presence interface {
	// Set shows a as the status of the Discord application appID, the
	// number Discord's developer portal shows, which names it: the SDK's
	// Client::SetApplicationId, an Activity of a's fields, and
	// Client::UpdateRichPresence. It returns ErrNoDiscord while the Discord
	// app isn't installed or isn't signed in, and ErrNoWindow while
	// MixMusic shows no window. On iOS appID is the build's application
	// (Account.App), and Set returns ErrNotLinked while no account is
	// linked; it refreshes the account's token as it nears its end.
	Set(ctx context.Context, appID string, a Activity) error
	// Clear removes the status.
	Clear(ctx context.Context) error
	// Notices returns the notices of the licenses of the SDK and of what
	// it includes, which a build that has the SDK carries, for Settings ›
	// About to show. It connects to nothing.
	Notices() (string, error)
	// Close ends the SDK's client, which clears the status, and stops
	// running its callbacks. It returns once the client has ended, within
	// a few seconds, which the next call waits for: Go's caller bounds the
	// wait.
	Close() error
}

// Account is the user's Discord account, linked to MixMusic on this
// device, which an iPhone's or an iPad's status needs: there the Social
// SDK shows a status only for an account that approved it, once, on
// Discord's page of the application (OAuth2 with PKCE, the scopes of
// Client::GetDefaultPresenceScopes), which the SDK opens in the Discord
// app, or in a sheet of Discord's site where the app is missing. The
// account's tokens stay in the device's Keychain, and Presence refreshes
// them before they end, about every 7 days. Android's status needs no
// account: NewAccount returns errors.ErrUnsupported there, as in an iOS
// build without the SDK.
//
//mygo:native
type Account interface {
	// App returns the ID of the Discord application the build links
	// accounts to, and shows the status as: an iPhone's build takes it as
	// it's built, from DISCORD_APP_ID, in its URL scheme discord-<ID>,
	// which Discord's page sends the user back through. It returns "" for
	// a build without one, which links nothing.
	App() (string, error)
	// Linked returns the name of the Discord account linked on this
	// device, "" for none. It reads the Keychain, and connects to nothing.
	Linked() (string, error)
	// Link has the user approve MixMusic's status on their Discord
	// account, on Discord's page of the application, and keeps the
	// account's tokens: it returns the account's name once it's linked,
	// and ErrCanceled once the user closed the page without approving.
	// It replaces the account linked before, if any.
	Link(ctx context.Context) (string, error)
	// Unlink forgets the account: it ends the status, asks Discord to
	// revoke the account's token, and deletes the tokens from the
	// Keychain, which a failure to reach Discord doesn't keep.
	Unlink(ctx context.Context) error
	// Close lets go of the Account, which the linked account outlives.
	Close() error
}

// ErrNoDiscord is returned while the Discord app isn't installed, or isn't
// signed in, on the device: the status shows once it is.
var ErrNoDiscord = native.NewError("no_discord")

// ErrNotLinked is returned by Presence.Set on an iPhone or an iPad while no
// Discord account is linked, as once Discord refused the account's token,
// which the module then forgets: the status shows once one is linked.
var ErrNotLinked = native.NewError("not_linked")

// ErrCanceled is returned by Account.Link once the user closed the sheet
// of Discord's page without approving, as the SDK tells it. Coming back
// from the Discord app without deciding tells nothing: Link waits until
// its context ends, which Settings' cancel ends.
var ErrCanceled = native.NewError("canceled")

// ErrNoWindow is returned while MixMusic shows no window, as once it was
// swiped away from the recent apps while music plays: the SDK reaches the
// Discord app through MixMusic's activity, and Android ends what a closed
// one reached. The status shows again once MixMusic's window does.
var ErrNoWindow = native.NewError("no_window")

// ActivityType is what a status shows the user doing: the SDK's
// discordpp::ActivityTypes.
type ActivityType int

const (
	// Playing says "Playing" before the name.
	Playing ActivityType = 0
	// Listening says "Listening to", for music.
	Listening ActivityType = 2
	// Watching says "Watching".
	Watching ActivityType = 3
	// Competing says "Competing in".
	Competing ActivityType = 5
)

// StatusDisplay is what the member list shows beside the user's name: the
// SDK's discordpp::StatusDisplayTypes.
type StatusDisplay int

const (
	// ShowName shows the status's name.
	ShowName StatusDisplay = 0
	// ShowState shows its state, the second line.
	ShowState StatusDisplay = 1
	// ShowDetails shows its details, the first line.
	ShowDetails StatusDisplay = 2
)

// Activity is a status as the SDK's discordpp::Activity takes it: what a
// computer's status shows (package discord's Activity), its texts already
// fitted to Discord's limits. An empty text or picture and a time of 0 are
// left unset.
type Activity struct {
	// Type is the kind of status, Listening for music.
	Type ActivityType
	// Name follows the kind, as in "Listening to MixMusic". It is never
	// empty: unset, the SDK names the status "Game".
	Name string
	// StatusDisplay is what the member list shows.
	StatusDisplay StatusDisplay
	// Details and State are the status's two lines: the track's title and
	// its artists at first.
	Details, State string
	// Start and End are when the track started and when it ends, in Unix
	// milliseconds, for the time played and the time left: the SDK's
	// ActivityTimestamps.
	Start, End int64
	// LargeImage and SmallImage are the https addresses of the pictures,
	// the cover and the service's badge at first, and LargeText and
	// SmallText what each says as it is hovered: the SDK's ActivityAssets.
	LargeImage, LargeText, SmallImage, SmallText string
	// Buttons are up to two links under the status, which the others who
	// see the user's profile can open: Activity::AddButton.
	Buttons []Button
}

// Button is a link under the status: its label, and its http or https
// address.
type Button struct {
	Label, URL string
}
