// Package ownbuild holds build.js, which `bun run build` runs.
package ownbuild

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// asMyGo has this program stand in for mygo's command: it says how it was run.
const asMyGo = "MIXMUSIC_TEST_AS_MYGO"

func TestMain(m *testing.M) {
	if os.Getenv(asMyGo) != "" {
		fmt.Printf("%q %q", os.Args[1:], os.Getenv("MYGO_LDFLAGS"))
		return
	}
	os.Exit(m.Run())
}

// TestMacBuildTakesReleaseUpdates runs `bun run build` for Macs, whose app
// takes the updates of the release's, for both chips (#1805), and for others,
// whose own flags stay as they are.
func TestMacBuildTakesReleaseUpdates(t *testing.T) {
	bun, err := exec.LookPath("bun")
	if err == nil {
		_, err = os.Stat("../../node_modules/mygo-cli")
	}
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip("bun install wasn't run: ", err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const flag = "-X github.com/egoist/mygo.packageUpdateTarget=darwin-universal"
	own := ""
	if runtime.GOOS == "darwin" {
		own = flag
	}
	for _, c := range []struct {
		args      []string
		set, want string
	}{
		{nil, "", own},
		{[]string{"-skip-dmg", "-o", "out"}, "-X a.b=c", strings.TrimSpace("-X a.b=c " + own)},
		{[]string{"-platform", "darwin/arm64"}, "", flag},
		{[]string{"-platform", "darwin/arm64,"}, "", flag},
		{[]string{"--platform=darwin/amd64", "-debug"}, "-X a.b=c", "-X a.b=c " + flag},
		{[]string{"-platform", "linux/amd64", "-platform", "darwin/arm64,darwin/amd64"}, "", flag},
		{[]string{"-platform", "darwin/arm64,linux/amd64"}, "-X a.b=c", "-X a.b=c"},
		{[]string{"-platform", "windows/amd64"}, "", ""},
		{[]string{"-platform", "ios/arm64"}, "-I x", "-I x"},
		{[]string{"-platform"}, "", ""},
	} {
		cmd := exec.Command(bun, append([]string{"run", "--silent", "build", "--"}, c.args...)...)
		cmd.Dir = filepath.Join("..", "..")
		cmd.Env = append(os.Environ(), asMyGo+"=1", "MYGO_CLI_BINARY="+self, "MYGO_LDFLAGS="+c.set)
		out, err := cmd.CombinedOutput()
		if want := fmt.Sprintf("%q %q", append([]string{"build"}, c.args...), c.want); err != nil || string(out) != want {
			t.Errorf("bun run build %q, with the flags %q, ran mygo %s (%v), not %s", c.args, c.set, out, err, want)
		}
	}
}

// TestMyGoTakesTheTarget finds the variable that build.js sets in the MyGo the
// app is built with: a linker says nothing of one that is gone.
func TestMyGoTakesTheTarget(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/egoist/mygo").Output()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "updater.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"\tpackageUpdateTarget string\n", "return packageUpdateTarget\n", "Target: updateTarget()"} {
		if !strings.Contains(string(src), part) {
			t.Errorf("MyGo's updater.go has no %q: it names what an update is signed for otherwise now, so change build.js too", part)
		}
	}
}
