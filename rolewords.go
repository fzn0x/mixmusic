package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// wordsRoles has what screen readers call a switch, a heading and the like said
// in the app's language. On Windows MyGo gives those roles their words in
// English alone (egoist/mygo#4580), and the other systems have words of their
// own. Once a MyGo release has them in the window's language, this file can go.
// Tests set it. Two of MyGo's own stay: "region" and "complementary" where a
// landmark is told by its kind, as Narrator's list of them does, and "popup" of
// the panel that a colour well opens, which MyGo makes (colorWellOf).
var wordsRoles = runtime.GOOS == "windows"

// withRole gives e the role role, and its word (wordRole). The roles that
// roleWord knows are given with it alone, as TestRolesHaveWords checks.
func withRole(e ui.Element, role ui.AccessRole) ui.Element { return wordRole(e.Role(role), role) }

// wordRole has Windows' screen readers call e, which MyGo gave the role role, by
// the word of the app's language.
func wordRole(e ui.Element, role ui.AccessRole) ui.Element {
	if !wordsRoles {
		return e
	}
	return e.RoleDescription(roleWord(role))
}

// roleWord is what screen readers call role, "" for a role that Windows names
// itself.
func roleWord(role ui.AccessRole) string {
	switch role {
	case ui.RoleAlert:
		return locales.RoleAlert()
	case ui.RoleAlertDialog:
		return locales.RoleAlertDialog()
	case ui.RoleComplementary:
		return locales.RoleComplementary()
	case ui.RoleDialog:
		return locales.RoleDialog()
	case ui.RoleHeading:
		return locales.RoleHeading()
	case ui.RoleMain:
		return locales.RoleMain()
	case ui.RoleMenuButton:
		return locales.RoleMenuButton()
	case ui.RolePopup:
		return locales.RolePopup()
	case ui.RoleRadioGroup:
		return locales.RoleRadioGroup()
	case ui.RoleRegion:
		return locales.RoleRegion()
	case ui.RoleSwitch:
		return locales.RoleSwitch()
	}
	return ""
}
