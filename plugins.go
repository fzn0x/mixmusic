package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("plugins", 10, (*shell).pluginSettings) }

// pluginSettings list the plugins installed, which the user enables or
// removes. The web interface runs them, for now.
func (s *shell) pluginSettings() {
	s.groupWith(locales.PluginSettingsGroup(), func() {
		s.link("get-plugins", locales.PluginSettingsGetPlugins(), func() { s.navigate("/marketplace/plugins") })
		if opensFolders() {
			s.link("plugins-folder", locales.PluginSettingsOpenFolder(), func() { s.openFolder(addons.KindPlugin) })
		}
		s.link("reload-plugins", locales.PluginSettingsReload(), func() {
			s.plugins.Retry()
			s.inv = s.svc.Addons.Reload()
			s.touch()
		})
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
				on := ui.NewSignal(slices.Contains(s.set.EnabledPlugins, p.ID))
				s.switchOf(on, locales.PluginSettingsEnable(p.Name)).Key("plugin-" + p.ID).OnChange(func() { s.enablePlugin(p, on.Peek()) })
				// A question the user turned down leaves the plugin as it was.
				ui.Watch(s.asking.Get, func(q, _ *question) {
					if q == nil {
						on.Set(slices.Contains(s.set.EnabledPlugins, p.ID))
					}
				})
				if !p.Builtin {
					s.iconButton("remove-plugin-"+p.ID, "trash", locales.PluginSettingsRemoveLabel(p.Name), false, 16).OnClick(func() {
						s.ask(locales.PluginSettingsRemoveTitle(p.Name), locales.PluginSettingsRemoveBody(), locales.PluginSettingsRemove(), func() {
							s.uninstall(addons.KindPlugin, addons.Entry{ID: p.ID, Name: p.Name})
						})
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
				s.iconButton("forget-port-"+p.ID+"-"+strconv.Itoa(port), "close",
					locales.PluginPortForgetLabel(p.Name, strconv.Itoa(port)), false, 16).OnClick(func() {
					if err := s.svc.Addons.ForgetPluginPort(p.ID, port); err != nil {
						s.tell(noticeOf(err))
					} else {
						s.touch()
					}
				})
			})
		}
	}
}
