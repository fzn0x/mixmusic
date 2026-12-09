package settings

import (
	"slices"
	"strings"
)

// DefaultRegistryURL is the community registry in MixMusic's repository.
const DefaultRegistryURL = "https://raw.githubusercontent.com/fzn0x/mixmusic/main/community/registry-2.json"

// WebRegistryURL is the registry of the add-ons of the web interface,
// which the versions of MixMusic before its own interface read, and kept
// in their settings.
const WebRegistryURL = "https://raw.githubusercontent.com/fzn0x/mixmusic/main/community/registry.json"

// Addons are the plugins that run, and where more come from.
type Addons struct {
	// EnabledPlugins are the IDs of the plugins that run.
	EnabledPlugins []string `json:"enabledPlugins"`
	// RegistryURL is the address of the community registry of themes and
	// plugins.
	RegistryURL string `json:"registryUrl"`
	// PluginPorts are the answers the user gave when a plugin asked to
	// connect to a port of this computer: true to allow it, false to
	// refuse it, by plugin ID and port. A port with no answer is asked.
	PluginPorts map[string]map[int]bool `json:"pluginPorts"`
}

// defaultAddons are the add-ons of a new install: no plugin runs.
func defaultAddons() Addons {
	var a Addons
	a.EnabledPlugins = []string{}
	a.RegistryURL = DefaultRegistryURL
	a.PluginPorts = map[string]map[int]bool{}
	return a
}

// clean is a with each plugin once, and d's registry in place of one that
// isn't on HTTPS, or is the web interface's.
func (a Addons) clean(d Addons) Addons {
	plugins := []string{}
	for _, id := range a.EnabledPlugins {
		if ValidID(id) && !slices.Contains(plugins, id) {
			plugins = append(plugins, id)
		}
	}
	a.EnabledPlugins = plugins
	ports := map[string]map[int]bool{}
	for id, answers := range a.PluginPorts {
		for port, allowed := range answers {
			if ValidID(id) && port >= 1 && port <= 65535 {
				if ports[id] == nil {
					ports[id] = map[int]bool{}
				}
				ports[id][port] = allowed
			}
		}
	}
	a.PluginPorts = ports
	if !strings.HasPrefix(a.RegistryURL, "https://") || a.RegistryURL == WebRegistryURL {
		a.RegistryURL = d.RegistryURL
	}
	return a
}
