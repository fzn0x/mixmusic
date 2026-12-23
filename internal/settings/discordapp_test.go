package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// jobHeader finds a job's first line in a workflow's jobs.
var jobHeader = regexp.MustCompile(`(?m)^  [A-Za-z0-9_-]+:\s*$`)

// TestDiscordAppLinkedIn keeps the release's builds linking MixMusic's
// Discord application into DefaultDiscordAppID (#1151): -X of a variable
// the program doesn't have sets nothing, silently, and the release would
// show nothing on Discord until each user pasted an ID. The script names
// this package's variable, both build scripts source it, the release checks
// the secret with it before anything builds, each step of the release's
// workflow and of android-apks.yml that builds passes it the secret, and the
// betas and the nightly build with android-apks.yml and their secrets, and
// with desktop-apps.yml, which only the release hands all of its own.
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
	// betas' do: the same pack, checked by the same SHA-256, wherever both
	// read it from, before the build, with Java 21 for Prefab; the TV's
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
			if k == "SDK_ZIP" || k == "SDK_SHA256" {
				got[k] = v
			}
		}
		return got
	}
	if got, want := pack(".github/workflows/release.yml"), pack(betas); len(want) != 2 || !reflect.DeepEqual(got, want) {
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
	// Its build runs others' packages, so its token only reads, and the SDK
	// comes with the deploy key, in that step alone (#1473).
	if !strings.Contains(android, "\n    permissions:\n      contents: read\n") || strings.Contains(android, ": write") {
		t.Error("release.yml's Android job's token can write")
	}
	for _, step := range strings.Split(release, "\n      - ") {
		if !strings.HasPrefix(step, "name: Discord's Social SDK\n") && strings.Contains(step, "secrets.DISCORD_SDK_DEPLOY_KEY") {
			t.Errorf("release.yml gives the SDK's key to more than its SDK step:\n%s", step)
		}
	}
	sdk, java, build, check := -1, -1, -1, -1
	for i, step := range strings.Split(android, "\n      - ") {
		switch {
		case strings.HasPrefix(step, "uses: actions/checkout@"):
			if !strings.Contains(step, "persist-credentials: false") {
				t.Errorf("release.yml's Android job keeps its token in git's config:\n%s", step)
			}
		case strings.HasPrefix(step, "name: Discord's Social SDK\n"):
			sdk = i
			sdkKeyStep(t, "release.yml", step)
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
	// android-apks.yml builds the APKs of the betas and the nightly, and
	// desktop-apps.yml theirs and the release's apps for computers (#1526).
	for _, name := range []string{".github/workflows/release.yml", ".github/workflows/android-apks.yml", ".github/workflows/desktop-apps.yml"} {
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
	// The workflows that publish its APKs hand it their secrets, and let its
	// build job, which runs others' packages, only read (#1473).
	for _, name := range []string{".github/workflows/beta.yml", ".github/workflows/nightly.yml"} {
		text := read(name)
		if !strings.Contains(text, "uses: ./.github/workflows/android-apks.yml\n    with:\n      ref: ") ||
			!strings.Contains(text, "\n    secrets: inherit\n") {
			t.Errorf("%s doesn't build with android-apks.yml and its secrets", name)
		}
		// The build job's own permissions, or else the workflow's.
		jobs := strings.Index(text, "\njobs:\n")
		start := strings.Index(text, "\n  build:\n")
		if jobs < 0 || start < jobs {
			t.Errorf("%s has no build job", name)
			continue
		}
		job := text[start+1:]
		if next := jobHeader.FindStringIndex(job[len("  build:\n"):]); next != nil {
			job = job[:len("  build:\n")+next[0]]
		}
		writes := strings.Contains(text[:jobs], "\n  contents: write")
		if strings.Contains(job, "\n    permissions:") {
			writes = !strings.Contains(job, "\n      contents: read\n")
		}
		if writes {
			t.Errorf("%s lets android-apks.yml's build job write", name)
		}
	}
	// A secret reaches desktop-apps.yml only if its caller hands it over
	// (#1526). The release hands all: without them its apps would build
	// unsigned, with no update files and no Discord application, and it would
	// publish them. The test builds name theirs, and never the updater's key:
	// with it they'd make update files that installed copies take.
	desktop := func(name, job string) string {
		text := read(name)
		start := strings.Index(text, "\n  "+job+":\n")
		if start < 0 {
			t.Fatalf("%s has no %s job", name, job)
		}
		text = text[start+len("\n  "+job+":\n"):]
		if next := jobHeader.FindStringIndex(text); next != nil {
			text = text[:next[0]]
		}
		if !strings.Contains(text, "\n    uses: ./.github/workflows/desktop-apps.yml\n") {
			t.Errorf("%s's %s job doesn't build with desktop-apps.yml", name, job)
		}
		return text
	}
	if job := desktop(".github/workflows/release.yml", "build"); !strings.Contains(job, "\n    secrets: inherit\n") {
		t.Errorf("release.yml doesn't hand its secrets to desktop-apps.yml:\n%s", job)
	}
	for _, name := range []string{".github/workflows/beta.yml", ".github/workflows/nightly.yml"} {
		job := desktop(name, "desktop")
		if !strings.Contains(job, "\n      "+secret+"\n") {
			t.Errorf("%s doesn't hand DISCORD_APP_ID to desktop-apps.yml:\n%s", name, job)
		}
		if strings.Contains(job, "secrets: inherit") || strings.Contains(job, "MYGO_UPDATER_PRIVATE_KEY:") {
			t.Errorf("%s hands desktop-apps.yml the updater's key:\n%s", name, job)
		}
	}
}

// TestPhoneBuildsReadDiscordSDK keeps Discord's Social SDK (#1151) in the
// phones' APKs that android-apks.yml builds for the betas and the nightly,
// and keeps the SDK in the job that reads it. Discord gives the SDK only to
// a developer signed in to its portal, so the job clones it from a private
// repository with a read-only deploy key (#1473), which only that step gets
// and which is gone once the clone is. An artifact or a cache would hand the
// SDK to anyone, the repository being public. The job's token only reads,
// since the build runs others' packages.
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
		"persist-credentials: false", "\n    permissions:\n      contents: read\n",
		"      DISCORD_SDK_DEPLOY_KEY:\n        required: false\n",
	} {
		if !strings.Contains(apks, want) {
			t.Errorf("android-apks.yml lacks %q", want)
		}
	}
	if strings.Contains(apks, ": write") {
		t.Error("android-apks.yml's token can write")
	}
	for _, step := range strings.Split(apks, "\n      - ") {
		if strings.HasPrefix(step, "name: Discord's Social SDK\n") {
			sdkKeyStep(t, "android-apks.yml", step)
		} else if strings.Contains(step, "secrets.DISCORD_SDK_DEPLOY_KEY") {
			t.Errorf("a step of android-apks.yml other than the SDK's gets its key:\n%s", step)
		}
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

// sdkKeyStep checks a workflow's step "Discord's Social SDK" (#1473): it
// clones the SDK's private repository with the deploy key from its secret,
// GitHub's own host keys alone pinned, deletes the key's file before it
// checks the zip, and isn't given the job's token.
func sdkKeyStep(t *testing.T, name, step string) {
	t.Helper()
	for _, want := range []string{
		"SDK_KEY: ${{ secrets.DISCORD_SDK_DEPLOY_KEY }}", "SDK_REPO: fzn0x/mixmusic-discord-sdk\n",
		"-o StrictHostKeyChecking=yes", "-o UserKnownHostsFile=$hosts", "-o GlobalKnownHostsFile=/dev/null",
		"\n          github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n",
		`trap 'rm -f "$key"' EXIT`, "git clone -q --depth 1", "          fi\n" + `          rm -f "$key"` + "\n" + `          echo "$SDK_SHA256`,
	} {
		if !strings.Contains(step, want) {
			t.Errorf("%s's SDK step lacks %q", name, want)
		}
	}
	if strings.Contains(step, "github.token") || strings.Contains(step, "GH_TOKEN") || strings.Contains(step, "GITHUB_TOKEN") {
		t.Errorf("%s's SDK step is given the job's token", name)
	}
}
