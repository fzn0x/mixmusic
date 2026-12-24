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
	// betas' do, with discord-sdk.sh (TestDiscordSDKScript), before the
	// build, with Java 21 for Prefab; the TV's never (#1151).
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
	// The iOS job hands it to ios-ipa.yml (TestIPAReadsDiscordSDK).
	for _, step := range strings.Split(strings.Replace(release, jobOf(t, release, "ios"), "", 1), "\n      - ") {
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
			sdkKeyStep(t, "release.yml", step, "android")
			if !strings.Contains(step, "&& !matrix.tv") || !strings.Contains(step, "hashFiles('"+module+"') != ''") {
				t.Errorf("release.yml's Discord's Social SDK step runs for the TV's build or an old tag's:\n%s", step)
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
		text := jobOf(t, read(name), job)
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
		"java-version: '21'",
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
			sdkKeyStep(t, "android-apks.yml", step, "android")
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

// TestIPAReadsDiscordSDK keeps Discord's Social SDK in the IPA for iPhone
// and iPad that ios-ipa.yml builds for the release, the betas and the
// nightly (#1463), and in the job that reads it, as
// TestPhoneBuildsReadDiscordSDK does for the APKs. A caller that dropped
// DISCORD_APP_ID would get an IPA that shows nothing on Discord, from a job
// that passes, as a fork's dry run does.
func TestIPAReadsDiscordSDK(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	ipa := read("ios-ipa.yml")
	sdk := strings.Index(ipa, "\n      - name: Discord's Social SDK\n")
	build := strings.Index(ipa, "bash .github/scripts/build.sh ios/arm64")
	check := strings.Index(ipa, "\n      - name: What the IPA holds\n")
	upload := strings.Index(ipa, "\n      - uses: actions/upload-artifact@")
	if sdk < 0 || build < sdk || check < build || upload < check {
		t.Errorf("ios-ipa.yml doesn't read Discord's SDK, build, check the IPA and upload it, in that order: %d, %d, %d, %d", sdk, build, check, upload)
	}
	for _, want := range []string{
		"persist-credentials: false", "\n    permissions:\n      contents: read\n",
		"      DISCORD: ${{ secrets.DISCORD_APP_ID != '' }}\n",
	} {
		if !strings.Contains(ipa, want) {
			t.Errorf("ios-ipa.yml lacks %q", want)
		}
	}
	if strings.Contains(ipa, ": write") {
		t.Error("ios-ipa.yml's token can write")
	}
	for _, step := range strings.Split(ipa, "\n      - ") {
		if strings.HasPrefix(step, "name: Discord's Social SDK\n") {
			sdkKeyStep(t, "ios-ipa.yml", step, "ios")
		} else if strings.Contains(step, "secrets.DISCORD_SDK_DEPLOY_KEY") {
			t.Errorf("a step of ios-ipa.yml other than the SDK's gets its key:\n%s", step)
		}
		if strings.HasPrefix(step, "uses: actions/cache@") || strings.HasPrefix(step, "uses: actions/cache/save@") {
			t.Errorf("ios-ipa.yml saves a cache, which may hold Discord's SDK:\n%s", step)
		}
		if strings.HasPrefix(step, "uses: actions/upload-artifact@") && !strings.Contains(step, "\n          path: ipa/*\n") {
			t.Errorf("ios-ipa.yml uploads more than the IPA:\n%s", step)
		}
	}
	// Its callers name the two secrets it takes, and hand it no others.
	for _, name := range []string{"release.yml", "beta.yml", "nightly.yml"} {
		job := jobOf(t, read(name), "ios")
		for _, want := range []string{
			"\n    uses: ./.github/workflows/ios-ipa.yml\n", "\n    permissions:\n      contents: read\n",
			"\n      DISCORD_APP_ID: ${{ secrets.DISCORD_APP_ID }}\n",
			"\n      DISCORD_SDK_DEPLOY_KEY: ${{ secrets.DISCORD_SDK_DEPLOY_KEY }}\n",
		} {
			if !strings.Contains(job, want) {
				t.Errorf("%s's ios job lacks %q", name, want)
			}
		}
		if strings.Count(job, "${{ secrets.") != 2 || strings.Contains(job, "secrets: inherit") {
			t.Errorf("%s hands ios-ipa.yml more than its two secrets:\n%s", name, job)
		}
	}
}

// TestDiscordSDKScript keeps discord-sdk.sh, through which every workflow
// reads Discord's SDK (#1473), cloning its private repository with the
// deploy key and GitHub's own host keys alone, deleting the key's file
// before it reads the pack, and checking the pack of each system before it
// unpacks it and hands it to the build.
func TestDiscordSDKScript(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "scripts", "discord-sdk.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, want := range []string{
		"\nset -euo pipefail\n", "\nrepo=fzn0x/mixmusic-discord-sdk\n", `zip="discord-sdk-$1-$version.zip"`,
		"-o StrictHostKeyChecking=yes", "-o UserKnownHostsFile=$hosts", "-o GlobalKnownHostsFile=/dev/null",
		"\ngithub.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("discord-sdk.sh lacks %q", want)
		}
	}
	at := 0
	for _, want := range []string{
		`trap 'rm -f "$key"' EXIT`, `printf '%s\n' "$SDK_KEY" >"$key"`, "git clone -q --depth 1", "\n" + `rm -f "$key"` + "\n",
		`echo "$sum  $d/$zip" | shasum -a 256 -c -`, `unzip -q "$d/$zip"`, `echo "MIXMUSIC_DISCORD_SDK=$d/discord_social_sdk" >>"$GITHUB_ENV"`,
	} {
		i := strings.Index(script[at:], want)
		if i < 0 {
			t.Errorf("discord-sdk.sh lacks %q, or has it too early", want)
			continue
		}
		at += i
	}
	for _, system := range []string{"android", "ios"} {
		if !regexp.MustCompile(`(?m)^` + system + `\) sum=[0-9a-f]{64} ;;$`).MatchString(script) {
			t.Errorf("discord-sdk.sh pins no SHA-256 of %s's pack", system)
		}
	}
}

// jobOf is what a workflow holds of a job, after its header and up to the
// next job's.
func jobOf(t *testing.T, workflow, job string) string {
	t.Helper()
	_, text, ok := strings.Cut(workflow, "\n  "+job+":\n")
	if !ok {
		t.Fatalf("a workflow has no %s job", job)
	}
	if next := jobHeader.FindStringIndex(text); next != nil {
		text = text[:next[0]]
	}
	return text
}

// sdkKeyStep checks a workflow's step "Discord's Social SDK" (#1473): it
// runs discord-sdk.sh for its system with the deploy key from its secret,
// and isn't given the job's token.
func sdkKeyStep(t *testing.T, name, step, system string) {
	t.Helper()
	for _, want := range []string{
		"          SDK_KEY: ${{ secrets.DISCORD_SDK_DEPLOY_KEY }}\n",
		"        run: bash .github/scripts/discord-sdk.sh " + system + "\n",
	} {
		if !strings.Contains(step+"\n", want) {
			t.Errorf("%s's SDK step lacks %q", name, want)
		}
	}
	if strings.Contains(step, "github.token") || strings.Contains(step, "GH_TOKEN") || strings.Contains(step, "GITHUB_TOKEN") {
		t.Errorf("%s's SDK step is given the job's token", name)
	}
}
