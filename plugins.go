package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("plugins", 10, (*shell).pluginSettings) }

// pluginSettings list the plugins installed, which the user enables or
// removes. The web interface runs them, for now.
func (s *shell) pluginSettings() {
	s.groupWith(locales.PluginSettingsGroup(), func() {
		if s.link("get-plugins", locales.PluginSettingsGetPlugins()) {
			s.navigate("/marketplace/plugins")
		}
		if opensFolders() && s.link("plugins-folder", locales.PluginSettingsOpenFolder()) {
			s.openFolder(addons.KindPlugin)
		}
		if s.link("reload-plugins", locales.PluginSettingsReload()) {
			s.plugins.Retry()
			s.inv = s.svc.Addons.Reload()
		}
	}, func() {
		if len(s.inv.Plugins) == 0 {
			s.hint(locales.PluginSettingsNone())
		}
		for _, p := range s.inv.Plugins {
			desc := strings.TrimSpace(locales.PluginSettingsDescribed(p.Description, p.Author))
			if f := s.plugins.Failure(p.ID); f != "" {
				desc = locales.PluginSettingsFailed(desc, f)
			}
			s.row(p.Name+" "+p.Version, desc, func() {
				on := slices.Contains(s.set.EnabledPlugins, p.ID)
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&on).Label(locales.PluginSettingsEnable(p.Name)).Changed() {
					s.enablePlugin(p, on)
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if !p.Builtin && s.iconButton("remove-plugin-"+p.ID, "trash", locales.PluginSettingsRemoveLabel(p.Name), false, 16).Clicked() {
					s.ask(locales.PluginSettingsRemoveTitle(p.Name), locales.PluginSettingsRemoveBody(), locales.PluginSettingsRemove(), func() {
						s.uninstall(addons.KindPlugin, addons.Entry{ID: p.ID, Name: p.Name})
					})
				}
			})
		}
		s.pluginPorts()
		s.problems(addons.KindPlugin)
	})
}

// enablePlugin enables a plugin, once the user said they trust it, or
// disables it.
func (s *shell) enablePlugin(p addons.Plugin, on bool) {
	set := func() {
		ids := slices.DeleteFunc(slices.Clone(s.set.EnabledPlugins), func(id string) bool { return id == p.ID })
		if on {
			ids = append(ids, p.ID)
		}
		s.set.EnabledPlugins = ids
		s.save()
	}
	if !on || p.Builtin {
		set()
		return
	}
	body := locales.PluginSettingsEnableBody()
	if len(p.Permissions) > 0 {
		body = locales.PluginSettingsEnableAsks(strings.Join(p.Permissions, ", "))
	}
	s.ask(locales.PluginSettingsEnableTitle(p.Name), body, locales.PluginSettingsEnableButton(), set)
}

// pluginPorts lists the ports of this computer the user answered the
// plugins that asked to connect to them, each of which they can take back,
// for the plugin to ask again.
func (s *shell) pluginPorts() {
	for _, p := range s.inv.Plugins {
		answers := s.set.PluginPorts[p.ID]
		for _, port := range slices.Sorted(maps.Keys(answers)) {
			text := locales.PluginPortAllowed(strconv.Itoa(port))
			if !answers[port] {
				text = locales.PluginPortRefused(strconv.Itoa(port))
			}
			s.row(p.Name, text, func() {
				// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.iconButton("forget-port-"+p.ID+"-"+strconv.Itoa(port), "close",
					locales.PluginPortForgetLabel(p.Name, strconv.Itoa(port)), false, 16).OnClick(func() {
					if err := s.svc.Addons.ForgetPluginPort(p.ID, port); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					}
				})
			})
		}
	}
}
