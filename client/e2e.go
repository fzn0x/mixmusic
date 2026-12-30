//go:build e2e

package main

// The builds CI opens on an Android emulator and an iPhone simulator take
// MyGo's automation plugin, which listens where MYGO_AUTOMATION says, for
// .github/scripts/phone-check.sh to read the windows. Release builds leave
// it out, as they leave out the inspector.
import _ "github.com/egoist/mygo/plugins/automation"
