package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goRepo makes a repository whose main holds a module with a package,
// lib, whose F returns 1, and a test of it, and returns its folder.
func goRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	files(t, dir, map[string]string{
		"go.mod":          "module example.com/overlap\n\ngo 1.22\n",
		"README.md":       "A module.\n",
		"lib/lib.go":      "package lib\n\n// F is one.\nfunc F() int { return 1 }\n",
		"lib/lib_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != 1 {\n\t\tt.Fatal(F())\n\t}\n}\n",
	})
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", "base")
	return dir
}

// files writes each file, by its path in dir.
func files(t *testing.T, dir string, fs map[string]string) {
	t.Helper()
	for name, text := range fs {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// pull makes a branch off main that writes fs.
func pull(t *testing.T, dir, name string, fs map[string]string) {
	t.Helper()
	run(t, dir, "checkout", "-q", "-b", name, "main")
	files(t, dir, fs)
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", name)
	run(t, dir, "checkout", "-q", "main")
}

// this is a pull request that adds A, which calls F, and a test that A
// returns 1.
var this = map[string]string{
	"lib/a.go":      "package lib\n\n// A is F.\nfunc A() int { return F() }\n",
	"lib/a_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal(A())\n\t}\n}\n",
}

// TestOverlapBuild builds the pull request with all the others once. One
// of them fails go vet by itself, so it's left out of the set, which then
// fails a test with another: the one that brings the failure.
func TestOverlapBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("it runs go vet and go test")
	}
	dir := goRepo(t)
	pull(t, dir, "this", this)
	pull(t, dir, "fine", map[string]string{"lib/c.go": "package lib\n\n// C is three.\nfunc C() int { return 3 }\n"})
	pull(t, dir, "docs", map[string]string{"README.md": "A module of one package.\n"})
	// It fails alone, so not with this one.
	pull(t, dir, "broken", map[string]string{"lib/d.go": "package lib\n\n// D isn't a number.\nfunc D() int { return \"d\" }\n"})
	// F returns 2, and its test says so: A's says 1.
	pull(t, dir, "value", map[string]string{
		"lib/lib.go":      "package lib\n\n// F is two.\nfunc F() int { return 2 }\n",
		"lib/lib_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != 2 {\n\t\tt.Fatal(F())\n\t}\n}\n",
	})
	// A package for Windows alone, which go vet for Linux and macOS skips.
	pull(t, dir, "windows", map[string]string{"win/win_windows.go": "package win\n\n// W does nothing.\nfunc W() {}\n"})
	r, err := check(dir, "main", "this", []other{
		{"#1", "fine"}, {"#2", "docs"}, {"#3", "broken"}, {"#4", "value"}, {"#5", "windows"},
	}, options{build: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.base) > 0 || len(r.others) > 0 || r.alone != "" {
		t.Fatalf("base %v, conflicts %v, alone %q", r.base, r.others, r.alone)
	}
	// Only the test that failed, in its package, after the set.
	if r.fail == nil || r.fail.step != "TestA of ./lib" ||
		!slices.Equal(r.fail.culprits, []string{"#4"}) || !strings.Contains(r.fail.out, "TestA") {
		t.Fatalf("failure %+v", r.fail)
	}
	if !slices.Equal(r.ignored, []string{"#3"}) || r.merged != 5 {
		t.Errorf("ignored %v, %d merged", r.ignored, r.merged)
	}
	if s := r.String(); !strings.Contains(s, "fails TestA of ./lib") || !strings.Contains(s, "without #4") ||
		!strings.Contains(s, "fail without it: #3") {
		t.Errorf("the report:\n%s", s)
	}
	if out, err := git(dir, "worktree", "list"); err != nil || strings.Count(out, "\n") != 0 {
		t.Errorf("worktrees left: %q, %v", out, err)
	}
}

// TestOverlapBuildAlone builds a pull request that fails go vet alone
// with no other: its own checks tell why.
func TestOverlapBuildAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("it runs go vet")
	}
	dir := goRepo(t)
	pull(t, dir, "this", map[string]string{"lib/a.go": "package lib\n\n// A isn't a number.\nfunc A() int { return \"a\" }\n"})
	pull(t, dir, "fine", map[string]string{"lib/c.go": "package lib\n\n// C is three.\nfunc C() int { return 3 }\n"})
	r, err := check(dir, "main", "this", []other{{"#1", "fine"}}, options{build: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.alone != "go vet for linux" || r.built != 0 || r.fail != nil || r.merged != 1 {
		t.Errorf("alone %q, %d built, failure %v", r.alone, r.built, r.fail)
	}
}

// fakeRepo makes a repository of n pull requests beside this one, each
// adding a Go file of its own, x1.go to xn.go, and returns it with them.
func fakeRepo(t *testing.T, n int) (string, []other) {
	t.Helper()
	dir := goRepo(t)
	pull(t, dir, "this", this)
	var out []other
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("x%d", i)
		pull(t, dir, name, map[string]string{"lib/" + name + ".go": "package lib\n"})
		out = append(out, other{fmt.Sprintf("#%d", i), name})
	}
	return dir, out
}

// TestOverlapBuildsTheSetOnce counts the steps that run: the same for two
// open pull requests as for twelve, as those of the set, not of each pair.
func TestOverlapBuildsTheSetOnce(t *testing.T) {
	var counts []int
	for _, n := range []int{2, 12} {
		dir, others := fakeRepo(t, n)
		calls := 0
		r, err := check(dir, "main", "this", others, options{build: true, runStep: func(string, step) (string, bool) {
			calls++
			return "", true
		}})
		if err != nil {
			t.Fatal(err)
		}
		if r.fail != nil || r.built != n || r.merged != n {
			t.Errorf("%d others: failure %v, %d built, %d merged", n, r.fail, r.built, r.merged)
		}
		counts = append(counts, calls)
	}
	// The pull request's own vet for three systems, then the set's vet for
	// three and its tests.
	if !slices.Equal(counts, []int{7, 7}) {
		t.Errorf("steps run: %v", counts)
	}
}

// fails makes a fake step runner that fails go vet for Linux when the
// worktree holds each of the files.
func fails(files ...string) func(string, step) (string, bool) {
	return func(dir string, s step) (string, bool) {
		if s.goos != "linux" {
			return "", true
		}
		for _, f := range files {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
				return "", true
			}
		}
		return "lib: it doesn't vet", false
	}
}

// TestOverlapBisect names the pull request that brings a failure of the
// set, and the one it fails with.
func TestOverlapBisect(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		want  []string
	}{
		{"one", []string{"lib/a.go", "lib/x7.go"}, []string{"#7"}},
		{"first", []string{"lib/a.go", "lib/x1.go"}, []string{"#1"}},
		{"two", []string{"lib/a.go", "lib/x3.go", "lib/x9.go"}, []string{"#3", "#9"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, others := fakeRepo(t, 11)
			r, err := check(dir, "main", "this", others, options{build: true, runStep: fails(c.files...)})
			if err != nil {
				t.Fatal(err)
			}
			if r.fail == nil || !slices.Equal(r.fail.culprits, c.want) || r.fail.step != "go vet for linux" {
				t.Fatalf("failure %+v, want %v", r.fail, c.want)
			}
		})
	}
}

// TestOverlapBisectTheirs leaves out a pull request that fails with the
// others without this one, and passes the set without it.
func TestOverlapBisectTheirs(t *testing.T) {
	dir, others := fakeRepo(t, 5)
	r, err := check(dir, "main", "this", others, options{build: true, runStep: fails("lib/x4.go")})
	if err != nil {
		t.Fatal(err)
	}
	if r.fail != nil || !slices.Equal(r.ignored, []string{"#4"}) || r.built != 4 {
		t.Errorf("failure %v, ignored %v, %d built", r.fail, r.ignored, r.built)
	}
}

// testFails makes a fake step runner that fails TestX of ./lib, as gotest
// prints it, when the worktree holds each of the files, and records the
// steps of the tests it runs.
func testFails(steps *[]step, files ...string) func(string, step) (string, bool) {
	return func(dir string, s step) (string, bool) {
		if s.goos != "" {
			return "", true
		}
		*steps = append(*steps, s)
		for _, f := range files {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
				return "ok  \texample.com/overlap/lib\t0.1s", true
			}
		}
		return "    --- FAIL: TestX (0.00s)\n    FAIL\n    FAIL\texample.com/overlap/lib\t0.1s\n    gotest: example.com/overlap/lib TestX failed 4 times.", false
	}
}

// TestOverlapNarrowsTheTests runs only the test that failed, in its
// package, once the set fails the tests.
func TestOverlapNarrowsTheTests(t *testing.T) {
	dir, others := fakeRepo(t, 6)
	var ran []step
	r, err := check(dir, "main", "this", others, options{build: true, runStep: testFails(&ran, "lib/a.go", "lib/x5.go")})
	if err != nil {
		t.Fatal(err)
	}
	if r.fail == nil || !slices.Equal(r.fail.culprits, []string{"#5"}) || r.fail.step != "TestX of ./lib" {
		t.Fatalf("failure %+v", r.fail)
	}
	for _, s := range ran[1:] {
		if !slices.Equal(s.run, []string{"TestX"}) || !slices.Equal(s.packages, []string{"./lib"}) {
			t.Errorf("after the set, a step of %v of %v", s.run, s.packages)
		}
	}
}

// TestOverlapOwnFailure names a failure of the set that the pull request
// has without the others its own, without a bisect, and one the base has
// too the base's, which doesn't fail the check.
func TestOverlapOwnFailure(t *testing.T) {
	t.Run("own", func(t *testing.T) {
		dir, others := fakeRepo(t, 6)
		var ran []step
		r, err := check(dir, "main", "this", others, options{build: true, runStep: testFails(&ran, "lib/a.go")})
		if err != nil {
			t.Fatal(err)
		}
		if r.fail == nil || !r.fail.own || len(r.fail.culprits) > 0 || r.onBase != "" {
			t.Fatalf("failure %+v, on the base %q", r.fail, r.onBase)
		}
		// The set, the pull request alone, the base.
		if len(ran) != 3 {
			t.Errorf("%d test steps", len(ran))
		}
		if !strings.Contains(r.String(), "fails it without them too") {
			t.Errorf("report:\n%s", r)
		}
	})
	t.Run("base", func(t *testing.T) {
		dir, others := fakeRepo(t, 6)
		var ran []step
		r, err := check(dir, "main", "this", others, options{build: true, runStep: testFails(&ran)})
		if err != nil {
			t.Fatal(err)
		}
		if r.fail != nil || r.onBase != "TestX of ./lib" {
			t.Fatalf("failure %+v, on the base %q", r.fail, r.onBase)
		}
	})
}

// TestNarrow reads the failed tests and their packages from what gotest
// prints, and keeps a step whole when it can't name them.
func TestNarrow(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n"})
	b := &builder{dir: dir}
	whole := step{packages: []string{".", "./a", "./b"}}
	for _, c := range []struct {
		name, out string
		want      step
	}{
		{"tests", "    --- FAIL: TestB (0.00s)\n        --- FAIL: TestB/sub (0.00s)\n    FAIL\n    FAIL\texample.com/m\t1.2s\n    --- FAIL: TestA (0.10s)\nFAIL\texample.com/m/b\t0.1s\n", step{packages: []string{".", "./b"}, run: []string{"TestA", "TestB"}}},
		{"panic", "--- FAIL: TestA (0.00s)\npanic: boom\nFAIL\texample.com/m\t0.1s\n", whole},
		{"nothing named", "FAIL\texample.com/m [build failed]\n", whole},
		{"another module", "--- FAIL: TestA (0.00s)\nFAIL\texample.com/other\t0.1s\n", step{packages: whole.packages, run: []string{"TestA"}}},
	} {
		got := b.narrow(whole, c.out)
		if !slices.Equal(got.packages, c.want.packages) || !slices.Equal(got.run, c.want.run) {
			t.Errorf("%s: %v of %v, want %v of %v", c.name, got.run, got.packages, c.want.run, c.want.packages)
		}
	}
	if v := (step{goos: "linux", packages: whole.packages}); !slices.Equal(b.narrow(v, "--- FAIL: TestA (0s)\n").packages, v.packages) || b.narrow(v, "--- FAIL: TestA (0s)\n").run != nil {
		t.Error("go vet narrowed")
	}
}
