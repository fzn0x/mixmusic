package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestDiscordAppLinkedIn keeps the release's builds linking MixMusic's
// Discord application into DefaultDiscordAppID (#1151): -X of a variable
// the program doesn't have sets nothing, silently, and the release would
// show nothing on Discord until each user pasted an ID. The script names
// this package's variable, both build scripts source it, the release checks
// the secret with it before anything builds, and each step of the release's
// and the beta's workflows that builds passes it the secret.
func TestDiscordAppLinkedIn(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	want := "-X " + reflect.TypeFor[Desktop]().PkgPath() + ".DefaultDiscordAppID=$discord_app"
	if script := read(".github/scripts/discordapp.sh"); !strings.Contains(script, want) {
		t.Errorf("discordapp.sh doesn't link the application in with %q", want)
	}
	for _, name := range []string{".github/scripts/build.sh", ".github/scripts/android-build.sh"} {
		if !strings.Contains(read(name), `. "$(dirname "$0")/discordapp.sh"`) {
			t.Errorf("%s doesn't source discordapp.sh", name)
		}
	}
	// The release checks the secret before anything builds.
	if !strings.Contains(read(".github/workflows/release.yml"), "( . .github/scripts/discordapp.sh )") {
		t.Error("release.yml doesn't check DISCORD_APP_ID with discordapp.sh before the builds")
	}
	const secret = "DISCORD_APP_ID: ${{ secrets.DISCORD_APP_ID }}"
	for _, name := range []string{".github/workflows/release.yml", ".github/workflows/beta.yml"} {
		builds := 0
		// The steps of the jobs, as these workflows indent them.
		for _, step := range strings.Split(read(name), "\n      - ") {
			if !strings.Contains(step, "bash .github/scripts/build.sh") && !strings.Contains(step, "bash .github/scripts/android-build.sh") {
				continue
			}
			builds++
			if !strings.Contains(step, secret) {
				t.Errorf("a step of %s builds without the secret DISCORD_APP_ID:\n%s", name, step)
			}
		}
		if builds == 0 {
			t.Errorf("no step of %s builds", name)
		}
	}
}
