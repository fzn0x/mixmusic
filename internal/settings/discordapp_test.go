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
	// The release's APKs for phones take Discord's Social SDK as the
	// betas' do: the same pack from the same draft release, checked by the
	// same SHA-256, before the build, with Java 21 for Prefab; the TV's
	// never (#1151). The betas' build is beta.yml's, or android-apks.yml's
	// where it has one.
	betas := ".github/workflows/beta.yml"
	if _, err := os.Stat(filepath.Join(root, ".github", "workflows", "android-apks.yml")); err == nil {
		betas = ".github/workflows/android-apks.yml"
	}
	pack := func(name string) map[string]string {
		got := map[string]string{}
		for _, line := range strings.Split(read(name), "\n") {
			k, v, _ := strings.Cut(strings.TrimSpace(line), ": ")
			if k == "SDK_TAG" || k == "SDK_ZIP" || k == "SDK_SHA256" {
				got[k] = v
			}
		}
		return got
	}
	if got, want := pack(".github/workflows/release.yml"), pack(betas); len(want) != 3 || !reflect.DeepEqual(got, want) {
		t.Errorf("release.yml takes Discord's SDK as %v, %s as %v", got, betas, want)
	}
	sdk, java, build := -1, -1, -1
	for i, step := range strings.Split(read(".github/workflows/release.yml"), "\n      - ") {
		switch {
		case strings.HasPrefix(step, "name: Discord's Social SDK\n"):
			sdk = i
			if !strings.Contains(step, "&& !matrix.tv") || !strings.Contains(step, "sha256sum -c") {
				t.Errorf("release.yml's Discord's Social SDK step runs for the TV's build, or doesn't check the pack:\n%s", step)
			}
		case strings.HasPrefix(step, "uses: actions/setup-java@") && strings.Contains(step, "java-version: '21'"):
			java = i
		case strings.HasPrefix(step, "name: Build\n") && strings.Contains(step, "android-build.sh"):
			build = i
		}
	}
	if sdk < 0 || java < 0 || build < 0 || sdk > build || java > build {
		t.Errorf("release.yml's Android job doesn't take Discord's SDK and Java 21 before its build: steps %d, %d, %d", sdk, java, build)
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
