package main

// Settings › Desktop › AI assistants (#477): whether the AI assistants of
// this computer that speak MCP may control MixMusic, how to add MixMusic
// to one, and those connected. It is off at first; internal/app's
// assistant*.go serves them, through internal/mcp.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("desktop", 20, (*shell).assistantSettings) }

// The words of the settings' search, and where the docs tell how to add
// MixMusic to an assistant.
const (
	assistantWords = "ai assistant assistants mcp model context protocol agent llm chat chatbot claude control command server"
	// assistantHelp is where docs/ai-assistants.md tells how to add
	// MixMusic to an assistant.
	assistantHelp = "https://fzn0x.github.io/mixmusic/docs/ai-assistants/"
)

// assistantSettings turn AI assistants on and off, and, while they're on,
// show the command an assistant starts and its configuration, to copy,
// and the assistants connected.
func (s *shell) assistantSettings() {
	k := &s.lk
	s.group(locales.AssistantsTitle(), func() {
		s.row(locales.AssistantsSwitch(), locales.AssistantsAbout(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.AssistantControl).Label(locales.AssistantsSwitch()).Changed() {
				s.save()
			}
		}, assistantWords)
		if !s.set.AssistantControl {
			return
		}
		st := s.svc.System.AssistantStatus()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.Problem != "" {
			s.rowWith(locales.AssistantsProblemTitle(), func() {
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.AssistantsProblem(st.Problem)).Style(style.TextColor(k.danger))
			}, func() {}, assistantWords)
			return
		}
		s.rowWith(locales.AssistantsCommand(), func() {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.Command).Style(style.TextColor(k.text))
			ui.Text(locales.AssistantsCommandNote())
		}, func() {
			s.button("assistant-command", locales.AssistantsCopy(), false).Label(locales.AssistantsCopyCommand()).OnClick(func() {
				copyText(st.Command)
			})
		}, assistantWords)
		s.rowWith(locales.AssistantsConfiguration(), func() {
			ui.Text(locales.AssistantsConfigNote())
			s.linkOf(locales.AssistantsHowTo(), assistantHelp)
		}, func() {
			s.button("assistant-config", locales.AssistantsCopy(), false).Label(locales.AssistantsCopyConfig()).OnClick(func() {
				copyText(st.Config)
			})
		}, assistantWords)
		s.found("", st.Config, func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(st.Config).Style(style.FontSize(k.captionSize()), style.Font(monospace()), style.TextColor(k.muted)).Padding(0, 0, 12).Selectable()
		})
		connected := locales.AssistantsNone()
		if len(st.Connected) > 0 {
			connected = locales.AssistantsConnected(strings.Join(st.Connected, locales.AssistantsNameSeparator()))
		}
		s.row(locales.AssistantsConnectedTitle(), connected, func() {}, assistantWords)
	})
}
