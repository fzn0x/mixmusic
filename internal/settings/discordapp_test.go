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
	// The Android job's steps: from its header to the next job's. A tag
	// from before the module that takes the SDK builds without it, and its
	// APKs aren't checked for it: the steps name the module's file, which
	// must be where they look.
	release := read(".github/workflows/release.yml")
	android := ""
	if start := strings.Index(release, "\n  android:\n"); start >= 0 {
		lines := strings.SplitAfter(release[start+1:], "\n")
		n := len(lines[0])
		for _, line := range lines[1:] {
			if len(line) > 2 && strings.HasPrefix(line, "  ") && line[2] != ' ' && line[2] != '#' && line[2] != '\n' {
				break
			}
			n += len(line)
		}
		android = release[start+1 : start+1+n]
	}
	const module = "internal/discordphone/kotlin/build.gradle.kts"
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(module))); err != nil {
		t.Errorf("release.yml's Android job looks for the Discord module at %s: %v", module, err)
	}
	sdk, java, build, check := -1, -1, -1, -1
	for i, step := range strings.Split(android, "\n      - ") {
		switch {
		case strings.HasPrefix(step, "uses: actions/checkout@"):
			if !strings.Contains(step, "persist-credentials: false") {
				t.Errorf("release.yml's Android job keeps its token, which can write, in git's config:\n%s", step)
			}
		case strings.HasPrefix(step, "name: Discord's Social SDK\n"):
			sdk = i
			if !strings.Contains(step, "&& !matrix.tv") || !strings.Contains(step, "hashFiles('"+module+"') != ''") ||
				!strings.Contains(step, "sha256sum -c") || !strings.Contains(step, `echo "MIXMUSIC_DISCORD_SDK=`) {
				t.Errorf("release.yml's Discord's Social SDK step runs for the TV's build or an old tag's, or doesn't check the pack or hand it to the build:\n%s", step)
			}
		case strings.HasPrefix(step, "uses: actions/setup-java@") && strings.Contains(step, "java-version: '21'"):
			java = i
			if !strings.Contains(step, "&& !matrix.tv") || !strings.Contains(step, "hashFiles('"+module+"') != ''") {
				t.Errorf("release.yml sets up Java 21 for the TV's build or an old tag's:\n%s", step)
			}
			if strings.Contains(step, "cache:") {
				t.Errorf("release.yml's Android job caches with setup-java, which may hold Discord's SDK:\n%s", step)
			}
		case strings.HasPrefix(step, "name: Build\n") && strings.Contains(step, "android-build.sh"):
			build = i
		case strings.HasPrefix(step, "name: The APKs' signatures and ABIs\n"):
			check = i
			if !strings.Contains(step, "libdiscord_partner_sdk.so") || !strings.Contains(step, "[ ! -f "+module+" ]") {
				t.Errorf("release.yml doesn't check the APKs for Discord's SDK, or checks an old tag's for it:\n%s", step)
			}
		case strings.HasPrefix(step, "uses: actions/cache@") || strings.HasPrefix(step, "uses: actions/cache/save@"):
			t.Errorf("release.yml's Android job saves a cache, which may hold Discord's SDK:\n%s", step)
		case strings.HasPrefix(step, "uses: actions/upload-artifact@") &&
			(strings.Contains(step, "RUNNER_TEMP") || strings.Contains(step, "runner.temp") || strings.Contains(step, "discord")):
			t.Errorf("release.yml's Android job uploads Discord's SDK:\n%s", step)
		}
	}
	if sdk < 0 || java < 0 || build < 0 || check < 0 || sdk > build || java > build || check < build {
		t.Errorf("release.yml's Android job doesn't take Discord's SDK and Java 21 before its build, and check its APKs after: steps %d, %d, %d, %d", sdk, java, build, check)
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
