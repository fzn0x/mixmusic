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
// the secret with it before anything builds, each step of the release's
// workflow and of android-apks.yml that builds passes it the secret, and the
// betas build with android-apks.yml and their secrets.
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
	// android-apks.yml builds the APKs of the betas.
	for _, name := range []string{".github/workflows/release.yml", ".github/workflows/android-apks.yml"} {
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
	// The betas hand it their secrets.
	for _, name := range []string{".github/workflows/beta.yml"} {
		if !strings.Contains(read(name), "uses: ./.github/workflows/android-apks.yml\n    with:\n      ref: ") ||
			!strings.Contains(read(name), "\n    secrets: inherit\n") {
			t.Errorf("%s doesn't build with android-apks.yml and its secrets", name)
		}
	}
}

// TestPhoneBuildsReadDiscordSDK keeps Discord's Social SDK (#1151) in the
// phones' APKs that android-apks.yml builds for the betas and the nightly,
// and keeps the SDK in the job that reads it. Discord gives the SDK only to
// a developer signed in to its portal, so the job reads it from a draft
// release, with a token that can write. An artifact or a cache would hand
// the SDK to anyone, the repository being public, and git's config would
// keep that token for every step after the checkout.
func TestPhoneBuildsReadDiscordSDK(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "android-apks.yml"))
	if err != nil {
		t.Fatal(err)
	}
	apks := strings.ReplaceAll(string(b), "\r\n", "\n")
	sdk := strings.Index(apks, "\n      - name: Discord's Social SDK\n")
	java := strings.Index(apks, "\n      - uses: actions/setup-java@")
	build := strings.Index(apks, "bash .github/scripts/android-build.sh")
	if sdk < 0 || java < 0 || build < sdk || build < java {
		t.Error("android-apks.yml doesn't read Discord's SDK and set up Java before it builds")
	}
	for _, want := range []string{
		`echo "MIXMUSIC_DISCORD_SDK=`, "sha256sum -c", "java-version: '21'",
		"persist-credentials: false", "\n    permissions:\n      contents: write\n",
	} {
		if !strings.Contains(apks, want) {
			t.Errorf("android-apks.yml lacks %q", want)
		}
	}
	for _, step := range strings.Split(apks, "\n      - ") {
		if strings.HasPrefix(step, "uses: actions/cache@") || strings.HasPrefix(step, "uses: actions/cache/save@") ||
			(strings.HasPrefix(step, "uses: actions/setup-java@") && strings.Contains(step, "cache:")) {
			t.Errorf("android-apks.yml saves a cache, which may hold Discord's SDK:\n%s", step)
		}
		if strings.HasPrefix(step, "uses: actions/upload-artifact@") &&
			(strings.Contains(step, "RUNNER_TEMP") || strings.Contains(step, "runner.temp") || strings.Contains(step, "discord")) {
			t.Errorf("android-apks.yml uploads Discord's SDK:\n%s", step)
		}
	}
}
