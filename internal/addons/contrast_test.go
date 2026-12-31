package addons

import (
	"maps"
	"regexp"
	"strings"
	"testing"
)

// readableColors are a theme's colours that all read.
var readableColors = map[string]string{
	"bg": "#ffffff", "surface": "#f6f6f6", "surface-2": "#ebebeb", "surface-3": "#dddddd", "border": "rgba(0, 0, 0, 0.14)",
	"text": "#000000", "text-muted": "#5a5a5a", "accent": "#0060b0", "accent-text": "#ffffff", "danger": "#b01020", "success": "#0a6040",
	"youtube": "#e62117", "spotify": "#14a84a",
	"tile-1": "#0060b0", "tile-2": "#a00040", "tile-3": "#0c5c0c", "tile-4": "#a03c08", "tile-text": "#ffffff",
}

// TestCheckContrast names each pair that doesn't read, its ratio and the
// nearest colour that does, and nothing else.
func TestCheckContrast(t *testing.T) {
	for _, c := range []struct {
		name string
		set  map[string]string
		// want are the starts of the lines told, and has what they hold.
		want, has []string
	}{
		{"all read", nil, nil, nil},
		{"muted text on every surface it's set on", map[string]string{"text-muted": "#8a8a8a"},
			[]string{"text-muted #8a8a8a on bg #ffffff", "text-muted #8a8a8a on surface #f6f6f6", "text-muted #8a8a8a on surface-2 #ebebeb"},
			[]string{"a contrast of 3.45:1, under 4.5:1; the nearest that reads: text-muted #"}},
		{"muted text on surface-3 alone, which MixMusic adjusts", map[string]string{"text-muted": "#666666"}, nil, nil},
		{"text on surface-3", map[string]string{"surface-3": "#606060"}, []string{"text #000000 on surface-3 #606060"}, []string{"reads: surface-3 #"}},
		{"a ratio just under isn't told as 4.50", map[string]string{"accent": "#0078d7"},
			[]string{"accent-text #ffffff on accent #0078d7"},
			[]string{"a contrast of 4.49:1", "accent-text #060606, or accent #0078d6"}},
		{"one tile", map[string]string{"tile-3": "#33cc33"}, []string{"tile-text #ffffff on tile-3 #33cc33"}, []string{"reads: tile-3 #"}},
		{"glass over the ground", map[string]string{"surface-2": "rgba(0, 0, 0, 0.5)"},
			[]string{"text-muted #5a5a5a on surface-2 rgba(0, 0, 0, 0.5)"}, nil},
		{"translucent ink", map[string]string{"danger": "rgba(176, 16, 32, 0.4)"}, []string{"danger rgba(176, 16, 32, 0.4) on bg #ffffff"}, nil},
		{"errors and confirmations", map[string]string{"danger": "#ff8080", "success": "#60d060"}, []string{"danger #ff8080 on bg", "success #60d060 on bg"}, nil},
		{"a colour that can't be read", map[string]string{"accent": "#12345"}, []string{`colors.accent, "#12345", can't be read`}, nil},
	} {
		th := Theme{Colors: maps.Clone(readableColors)}
		maps.Copy(th.Colors, c.set)
		var lines []string
		if err := th.CheckContrast(); err != nil {
			lines = strings.Split(err.Error(), "\n")
		}
		if len(lines) != len(c.want) {
			t.Errorf("%s: %d lines, want %d:\n%s", c.name, len(lines), len(c.want), strings.Join(lines, "\n"))
			continue
		}
		for i, w := range c.want {
			if !strings.HasPrefix(lines[i], w) {
				t.Errorf("%s: line %d is %q, want it to start with %q", c.name, i+1, lines[i], w)
			}
		}
		for _, h := range c.has {
			if !strings.Contains(strings.Join(lines, "\n"), h) {
				t.Errorf("%s: no %q in:\n%s", c.name, h, strings.Join(lines, "\n"))
			}
		}
	}
}

// unread reads what CheckContrast tells of th: the colours named for each
// pair, as "tile-text on tile-1".
func unread(t *testing.T, th Theme) map[string][][2]string {
	t.Helper()
	pairs := map[string][][2]string{}
	err := th.CheckContrast()
	if err == nil {
		return pairs
	}
	for line := range strings.SplitSeq(err.Error(), "\n") {
		m := unreadPair.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("a line of another form: %s", line)
		}
		var named [][2]string
		for _, c := range namedColor.FindAllStringSubmatch(m[3], -1) {
			named = append(named, [2]string{c[1], c[2]})
		}
		pairs[m[1]+" on "+m[2]] = named
	}
	return pairs
}

var (
	unreadPair = regexp.MustCompile(`^([a-z0-9-]+) .+ on ([a-z0-9-]+) .+ has a contrast of [0-9.]+:1, under 4\.5:1; the nearest that reads: (.+)$`)
	namedColor = regexp.MustCompile(`([a-z0-9-]+) (#[0-9a-f]{6})`)
)

// TestCheckContrastNames sets each colour the check names, by itself: the
// pair reads then, translucent inks among them.
func TestCheckContrastNames(t *testing.T) {
	for _, set := range []map[string]string{
		{"text-muted": "#8a8a8a"}, {"surface-3": "#606060"}, {"accent": "#0078d7"}, {"tile-3": "#33cc33"}, {"danger": "#ff8080"},
		{"accent": "#2a80c8", "accent-text": "rgba(255, 255, 255, 0.8)"}, {"tile-1": "#2a80c8", "tile-text": "rgba(255, 255, 255, 0.96)"},
	} {
		th := Theme{Colors: maps.Clone(readableColors)}
		maps.Copy(th.Colors, set)
		pairs := unread(t, th)
		if len(pairs) == 0 {
			t.Errorf("%v reads", set)
		}
		for pair, named := range pairs {
			if len(named) == 0 {
				t.Errorf("%v: no colour named for %s", set, pair)
			}
			for _, c := range named {
				fixed := Theme{Colors: maps.Clone(th.Colors)}
				fixed.Colors[c[0]] = c[1]
				if _, still := unread(t, fixed)[pair]; still {
					t.Errorf("%v: %s doesn't read with %s %s, which the check named", set, pair, c[0], c[1])
				}
			}
		}
	}
}

// TestPairs measures the pairs CheckContrast does, with the ratios it tells:
// one under the minimum doesn't read, and none is measured of a colour that
// can't be read.
func TestPairs(t *testing.T) {
	th := Theme{Colors: maps.Clone(readableColors)}
	th.Colors["accent"] = "#0078d7"
	pairs := th.Pairs()
	if len(pairs) != 14 {
		t.Fatalf("%d pairs, want 14: %v", len(pairs), pairs)
	}
	if p := pairs[0]; p.Ink != "text" || p.Ground != "bg" || p.Ratio != 21 || !p.Reads() {
		t.Errorf("first pair %+v, want text on bg at 21:1, reading", p)
	}
	for _, p := range pairs {
		if p.Ink == "accent-text" {
			if p.Ground != "accent" || p.Ratio != 4.49 || p.Reads() {
				t.Errorf("accent-text's pair %+v, want on accent at 4.49:1, not reading, as CheckContrast tells it", p)
			}
		} else if !p.Reads() {
			t.Errorf("%+v doesn't read", p)
		}
	}
	th.Colors["accent"] = "#12345"
	if pairs := th.Pairs(); pairs != nil {
		t.Errorf("a colour that can't be read: %v, want none", pairs)
	}
}
