package main

// Settings › Desktop › AI assistants (#477): whether the AI assistants of
// this computer that speak MCP may control MixMusic, how to add MixMusic
// to one, and those connected. It is off at first; internal/app's
// assistant*.go serves them, through internal/mcp.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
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
			s.toggle(func(st *settings.Settings) *bool { return &st.AssistantControl }, locales.AssistantsSwitch()).Key("assistant-control")
		}, assistantWords)
		if !s.set.AssistantControl {
			return
		}
		st := s.svc.System.AssistantStatus()
		if st.Problem != "" {
			s.rowWith(locales.AssistantsProblemTitle(), func() {
				ui.Text(locales.AssistantsProblem(st.Problem)).Style(style.TextColor(k.danger))
			}, func() {}, assistantWords)
			return
		}
		s.rowWith(locales.AssistantsCommand(), func() {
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
			ui.Text(st.Config).Style(style.FontSize(k.captionSize()), style.Font(monospace()), style.TextColor(k.muted), style.Padding(0, 0, 12)).Selectable()
		})
		connected := locales.AssistantsNone()
		if len(st.Connected) > 0 {
			connected = locales.AssistantsConnected(strings.Join(st.Connected, locales.AssistantsNameSeparator()))
		}
		s.row(locales.AssistantsConnectedTitle(), connected, func() {}, assistantWords)
	})
}
