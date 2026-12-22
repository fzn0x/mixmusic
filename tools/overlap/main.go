// Command overlap tells whether a pull request merges with each of the
// other open ones, and with -build, whether they build together. A pull
// request that conflicts with another open one conflicts with main once
// the other merges. Two that pass alone can fail together too: one changes
// a function the other's new code calls, or both add the same name to a
// package. CI runs its text merges while both are open, so that the one
// pushed last makes room; -build is run by hand, and main's CI, which runs
// everything after each merge, finds the rest.
//
// It works in two parts, in a worktree of its own that it removes after,
// without the resolutions git rerere recorded. First it merges the pull
// request's head into the base, as merging it would, then each other pull
// request into that, one at a time, and prints the files of each conflict.
// That is text only and takes seconds, however many are open:
//
//	go run ./tools/overlap -base origin/main -head HEAD '#217=refs/overlap/217' '#218=refs/overlap/218'
//
// With -build, it then merges the pull request with all the others that
// merged cleanly, onto the base, in one tree, and builds that once: go vet
// for Linux, Windows and macOS on the packages the whole set changes, on
// every package when it changes go.mod or go.sum, then the tests of those
// packages, with the command -test gives. The cost doesn't grow with the
// number of open pull requests, but with the size of what they change. A
// pull request that changes no Go code isn't built.
//
// When the set fails a step, it bisects the set to name the pull request
// that brings the failure, and the one it fails with. A failure that the
// culprits have without this pull request, or that one of them has alone,
// is theirs: it's left out of the set and the set is built again, so that
// a broken pull request doesn't fail every other.
//
// It exits 1 when the pull request conflicts with the base or with
// another, or fails a step with the others.
package main

import (
	"errors"
	"flag"
	"fmt"
	"go/build"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// other is another open pull request: its name, as the report gives it,
// and the ref of its head.
type other struct{ name, ref string }

// conflict is a merge that didn't go: whose, and in which files.
type conflict struct {
	name  string
	files []string
}

// failure is a step the whole set fails: which, the end of what it
// printed, and the pull requests that bring it, the last to join the set
// first.
type failure struct {
	step     string
	out      string
	culprits []string
	own      bool // the pull request fails it without the others too
}

// options are what check does beside merging.
type options struct {
	build bool     // build the whole set once, and test it
	test  []string // the command that runs tests, as go test does

	// prepare is a shell command run in the worktree before its tests,
	// for what they read that git doesn't hold: the plugins' JavaScript.
	prepare string

	// runStep, when set, runs a step in the worktree at dir in place of
	// go: it returns the end of what it printed, and whether it passed.
	runStep func(dir string, s step) (string, bool)
}

// report is what the merges came to.
type report struct {
	base    []string // the files the pull request conflicts with the base in
	merged  int      // the other pull requests it merges with
	others  []conflict
	alone   string   // with -build, the step the pull request fails on its own
	built   int      // the other pull requests the set was built with
	ignored []string // those it left out of the set: they fail without it
	left    []string // those that merged with it, but not with the rest of the set
	onBase  string   // a step the set failed that the base fails too, without any pull request
	fail    *failure
}

func main() {
	base := flag.String("base", "origin/main", "the branch the pull requests merge into")
	head := flag.String("head", "HEAD", "the pull request's head")
	repo := flag.String("repo", ".", "the repository")
	build := flag.Bool("build", false, "build the pull request merged with all the others once, vet it and test the packages they change")
	test := flag.String("test", "go test", "the command that runs the tests, with -build")
	prepare := flag.String("prepare", "", "a shell command run in the worktree before its tests, with -build")
	flag.Parse()
	var others []other
	for _, a := range flag.Args() {
		name, ref, ok := strings.Cut(a, "=")
		if !ok || name == "" || ref == "" {
			log.Fatalf("%q isn't name=ref", a)
		}
		others = append(others, other{name, ref})
	}
	r, err := check(*repo, *base, *head, others, options{build: *build, test: strings.Fields(*test), prepare: *prepare})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(r)
	if len(r.base) > 0 || len(r.others) > 0 || r.fail != nil {
		os.Exit(1)
	}
}

// check merges head into base, then each of others into that, and with
// o.build, all of them together.
func check(repo, base, head string, others []other, o options) (report, error) {
	// The worktree has a HEAD of its own, at the base: CI's HEAD, the
	// pull request, is the repository's. Name each commit as the
	// repository does.
	var err error
	if base, err = commit(repo, base); err != nil {
		return report{}, err
	}
	if head, err = commit(repo, head); err != nil {
		return report{}, err
	}
	others = slices.Clone(others)
	for i := range others {
		if others[i].ref, err = commit(repo, others[i].ref); err != nil {
			return report{}, err
		}
	}
	dir, err := os.MkdirTemp("", "overlap")
	if err != nil {
		return report{}, err
	}
	defer os.RemoveAll(dir)
	if _, err := git(repo, "worktree", "add", "-q", "--detach", dir, base); err != nil {
		return report{}, err
	}
	defer git(repo, "worktree", "remove", "--force", dir)
	var r report
	files, err := merge(dir, head, true)
	if err != nil || len(files) > 0 {
		r.base = files
		return r, err
	}
	merged, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return r, err
	}
	var clean []other
	for _, o := range others {
		files, err := merge(dir, o.ref, false)
		if err != nil {
			return r, err
		}
		if len(files) > 0 {
			r.others = append(r.others, conflict{o.name, files})
		} else {
			r.merged++
			clean = append(clean, o)
		}
		if err := reset(dir, merged); err != nil {
			return r, err
		}
	}
	if !o.build || len(r.others) > 0 {
		return r, nil
	}
	b := &builder{dir: dir, base: base, head: head, merged: merged, test: o.test, prepare: o.prepare, runStep: o.runStep}
	if len(b.test) == 0 {
		b.test = []string{"go", "test"}
	}
	return r, b.set(&r, clean)
}

// commit names the commit ref is, in repo.
func commit(repo, ref string) (string, error) {
	return git(repo, "rev-parse", "--verify", ref+"^{commit}")
}

// reset puts the worktree at dir back at commit, without what a merge or
// a step left.
func reset(dir, commit string) error {
	if _, err := git(dir, "reset", "-q", "--hard", commit); err != nil {
		return err
	}
	_, err := git(dir, "clean", "-q", "-f", "-d")
	return err
}

// merge merges ref into the worktree at dir, committing it when commit is
// set, and returns the files that conflict, after aborting the merge.
func merge(dir, ref string, commit bool) ([]string, error) {
	args := []string{"merge", "-q", "--no-ff", "--no-edit"}
	if !commit {
		args = append(args, "--no-commit")
	}
	if _, err := git(dir, append(args, ref)...); err == nil {
		return nil, nil
	}
	out, err := git(dir, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, fmt.Errorf("merging %s failed, though no file conflicts", ref)
	}
	if _, err := git(dir, "merge", "--abort"); err != nil {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// builder vets and tests the pull request merged with the others, in the
// worktree at dir.
type builder struct {
	dir, base, head, merged string // merged is the pull request merged into the base
	test                    []string
	prepare                 string
	runStep                 func(dir string, s step) (string, bool)
	changes                 map[string]change // by ref
}

// change is the Go code a pull request changes.
type change struct {
	packages []string // the folders of the Go files it changes, as go names them
	modules  bool     // it changes go.mod or go.sum
}

func (c change) none() bool { return len(c.packages) == 0 && !c.modules }

// step is what a merge passes or fails: go vet for a system, or the tests
// when goos is empty, of packages.
type step struct {
	goos     string
	packages []string
	run      []string // the tests, when not all of them
}

// all is every package of the module, as go names them.
var all = []string{"./..."}

// vetted are the systems go vet checks a merge for, as CI's does.
var vetted = []string{"linux", "windows", "darwin"}

func (s step) String() string {
	if s.goos != "" {
		return "go vet for " + s.goos
	}
	if len(s.run) > 0 {
		return strings.Join(s.run, ", ") + " of " + strings.Join(s.packages, " ")
	}
	return "the tests of " + strings.Join(s.packages, " ")
}

// changed tells the Go code that ref changes since it left base.
func (b *builder) changed(ref string) (change, error) {
	if c, ok := b.changes[ref]; ok {
		return c, nil
	}
	c, err := changed(b.dir, b.base, ref)
	if err != nil {
		return c, err
	}
	if b.changes == nil {
		b.changes = map[string]change{}
	}
	b.changes[ref] = c
	return c, nil
}

// changed tells the Go code that ref changes since it left base.
func changed(dir, base, ref string) (change, error) {
	out, err := git(dir, "diff", "--name-only", "--no-renames", base+"..."+ref)
	if err != nil || out == "" {
		return change{}, err
	}
	var c change
	for _, f := range strings.Split(out, "\n") {
		switch {
		case path.Base(f) == "go.mod" || path.Base(f) == "go.sum":
			c.modules = true
		case strings.HasSuffix(f, ".go"):
			p := "./" + path.Dir(f)
			if p == "./." {
				p = "."
			}
			if !slices.Contains(c.packages, p) {
				c.packages = append(c.packages, p)
			}
		}
	}
	return c, nil
}

// steps returns what to check of a set of pull requests: go vet for each
// system, on the packages they change, or those of the module when one
// changes go.mod or go.sum, then the tests of the packages they change.
func steps(cs []change) []step {
	var c change
	for _, x := range cs {
		c.modules = c.modules || x.modules
		for _, p := range x.packages {
			if !slices.Contains(c.packages, p) {
				c.packages = append(c.packages, p)
			}
		}
	}
	slices.Sort(c.packages)
	vet := c.packages
	if c.modules {
		vet = all
	}
	var ss []step
	if len(vet) == 0 {
		return nil
	}
	for _, goos := range vetted {
		ss = append(ss, step{goos: goos, packages: vet})
	}
	if len(c.packages) > 0 {
		ss = append(ss, step{packages: c.packages})
	}
	return ss
}

// set merges the pull request with all of clean, the others that merge
// with it, onto the base, and builds that once. When it fails a step, it
// names the pull requests that bring it.
func (b *builder) set(r *report, clean []other) error {
	hc, err := b.changed(b.head)
	if err != nil || hc.none() {
		return err
	}
	// It must pass alone first: when it doesn't, its own checks tell why,
	// and it isn't built with the others.
	if err := reset(b.dir, b.merged); err != nil {
		return err
	}
	for _, s := range steps([]change{hc}) {
		if s.goos == "" {
			continue
		}
		if _, ok := b.run(s); !ok {
			r.alone = s.String()
			return nil
		}
	}
	in := clean
	for {
		in, r.left, err = b.join(in)
		if err != nil {
			return err
		}
		r.built = len(in)
		cs := []change{hc}
		for _, o := range in {
			c, err := b.changed(o.ref)
			if err != nil {
				return err
			}
			cs = append(cs, c)
		}
		var failed *step
		var out string
		for _, s := range steps(cs) {
			log.Printf("%s of the pull request with %d others", s, len(in))
			var ok bool
			if out, ok = b.run(s); !ok {
				failed = &s
				break
			}
		}
		if failed == nil {
			return nil
		}
		// From here on only the tests that failed run: each build of
		// what follows takes a fraction of the whole suite's time.
		s := b.narrow(*failed, out)
		out = tail(out)
		// A failure the pull request has without the others is its own,
		// or the base's: the base's own checks tell why, not this one.
		own, err := b.fails(s, nil, true)
		if err != nil {
			return err
		}
		if own {
			onBase, err := b.fails(s, nil, false)
			if err != nil {
				return err
			}
			if onBase {
				r.onBase = s.String()
				return nil
			}
			r.fail = &failure{step: s.String(), out: out, own: true}
			return nil
		}
		culprits, err := b.bisect(s, in)
		if err != nil {
			return err
		}
		if len(culprits) == 0 {
			// The bisect found nothing: a failure that comes and goes.
			r.fail = &failure{step: s.String(), out: out}
			return nil
		}
		// A failure that they have without the pull request is theirs.
		theirs, err := b.fails(s, culprits, false)
		if err != nil {
			return err
		}
		if !theirs {
			r.fail = &failure{step: s.String(), out: out, culprits: names(culprits)}
			return nil
		}
		last := culprits[len(culprits)-1]
		r.ignored = append(r.ignored, last.name)
		in = slices.DeleteFunc(slices.Clone(in), func(o other) bool { return o.ref == last.ref })
	}
}

func names(in []other) []string {
	var ns []string
	for _, o := range in {
		ns = append(ns, o.name)
	}
	return ns
}

// join merges each of in into the worktree, over the pull request merged
// into the base, and returns those that merge, and those that don't.
func (b *builder) join(in []other) (joined []other, left []string, err error) {
	if err := reset(b.dir, b.merged); err != nil {
		return nil, nil, err
	}
	for _, o := range in {
		files, err := merge(b.dir, o.ref, true)
		if err != nil {
			return nil, nil, err
		}
		if len(files) > 0 {
			left = append(left, o.name)
			continue
		}
		joined = append(joined, o)
	}
	return joined, left, nil
}

// fails tells whether s fails with the pull requests of in merged: with
// the pull request itself when withHead is set, or over the base alone.
func (b *builder) fails(s step, in []other, withHead bool) (bool, error) {
	start := b.base
	if withHead {
		start = b.merged
	}
	if err := reset(b.dir, start); err != nil {
		return false, err
	}
	for _, o := range in {
		if _, err := merge(b.dir, o.ref, true); err != nil {
			return false, err
		}
	}
	log.Printf("%s with %s", s, strings.Join(names(in), " "))
	_, ok := b.run(s)
	return !ok, nil
}

// bisect finds, in the pull requests of in, which bring the failure of s
// that the whole of in has with the pull request: the first prefix of in
// to fail ends in the one that brings it, and the first prefix that fails
// with that one ends in the one it fails with, if it doesn't fail alone.
// It takes about two builds of s for each doubling of in.
func (b *builder) bisect(s step, in []other) ([]other, error) {
	var err error
	failsWith := func(sub []other) bool {
		var f bool
		if err == nil {
			f, err = b.fails(s, sub, true)
		}
		return f
	}
	// The smallest k that fails with in[:k].
	lo, hi := 0, len(in)
	for lo < hi {
		mid := (lo + hi) / 2
		if failsWith(in[:mid]) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if err != nil {
		return nil, err
	}
	if lo == 0 || lo > len(in) {
		// It fails with the pull request alone, or never.
		return nil, nil
	}
	last := in[lo-1]
	before := in[:lo-1]
	if failsWith([]other{last}) {
		return []other{last}, err
	}
	// The smallest j that fails with in[:j] and last.
	lo, hi = 0, len(before)
	for lo < hi {
		mid := (lo + hi) / 2
		if failsWith(append(slices.Clone(before[:mid]), last)) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if err != nil {
		return nil, err
	}
	if lo == 0 || lo > len(before) {
		return []other{last}, nil
	}
	return []other{before[lo-1], last}, nil
}

// run runs s in the worktree, on those of its packages that it holds for
// the system, and returns the end of what it printed and whether it
// passed.
func (b *builder) run(s step) (string, bool) {
	if b.runStep != nil {
		return b.runStep(b.dir, s)
	}
	goos := s.goos
	if goos == "" {
		goos = runtime.GOOS
	}
	pkgs := s.packages
	if !slices.Equal(pkgs, all) {
		pkgs = slices.DeleteFunc(slices.Clone(pkgs), func(p string) bool { return !b.holds(p, goos) })
		if len(pkgs) == 0 {
			return "", true
		}
	}
	var run []string
	if len(s.run) > 0 {
		run = []string{"-run", "^(" + strings.Join(s.run, "|") + ")$"}
	}
	args := slices.Concat(b.test, run, pkgs)
	var env []string
	if s.goos != "" {
		args = slices.Concat([]string{"go", "vet"}, pkgs)
		env = []string{"GOOS=" + s.goos}
	} else if b.prepare != "" {
		cmd := exec.Command("sh", "-c", b.prepare)
		cmd.Dir = b.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Sprintf("%s: %v\n%s", b.prepare, err, out), false
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = b.dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err == nil
}

// tail is the end of what a step printed, for the report.
func tail(out string) string {
	lines := strings.Split(out, "\n")
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	return strings.Join(lines, "\n")
}

var (
	failedTest    = regexp.MustCompile(`(?m)^[ \t]*--- FAIL: (Test[^\s/]*)[ \t]`)
	failedPackage = regexp.MustCompile(`(?m)^[ \t]*FAIL[ \t]+(\S+)[ \t]`)
	module        = regexp.MustCompile(`(?m)^module[ \t]+(\S+)`)
)

// narrow returns the part of s that failed, from what it printed: the
// tests that failed, in the packages they failed in. A step that isn't
// the tests, or a failure it can't name, a panic or a timeout, stays
// whole.
func (b *builder) narrow(s step, out string) step {
	if s.goos != "" || strings.Contains(out, "panic:") {
		return s
	}
	var names []string
	for _, m := range failedTest.FindAllStringSubmatch(out, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	if len(names) == 0 {
		return s
	}
	slices.Sort(names)
	n := step{packages: s.packages, run: names}
	mod, err := os.ReadFile(filepath.Join(b.dir, "go.mod"))
	m := module.FindSubmatch(mod)
	if err != nil || m == nil {
		return n
	}
	var pkgs []string
	for _, f := range failedPackage.FindAllStringSubmatch(out, -1) {
		p, ok := local(string(m[1]), f[1])
		if !ok {
			return n
		}
		if !slices.Contains(pkgs, p) {
			pkgs = append(pkgs, p)
		}
	}
	if len(pkgs) > 0 {
		slices.Sort(pkgs)
		n.packages = pkgs
	}
	return n
}

// local is the package of the module mod at the import path p, as go
// names it from the module's root.
func local(mod, p string) (string, bool) {
	if p == mod {
		return ".", true
	}
	if rest, ok := strings.CutPrefix(p, mod+"/"); ok {
		return "./" + rest, true
	}
	return "", false
}

// holds tells whether the worktree holds the package p with a Go file for
// goos, as ./... would match it: a change can remove a package, or touch
// one that builds only for another system.
func (b *builder) holds(p, goos string) bool {
	ctx := build.Default
	ctx.GOOS = goos
	ctx.CgoEnabled = ctx.CgoEnabled && goos == runtime.GOOS
	_, err := ctx.ImportDir(filepath.Join(b.dir, filepath.FromSlash(p)), 0)
	var none *build.NoGoError
	if errors.As(err, &none) {
		return false
	}
	if _, err := os.Stat(filepath.Join(b.dir, filepath.FromSlash(p))); err != nil {
		return false
	}
	return true
}

// git runs git in dir without rerere, which would hide a conflict behind a
// resolution recorded before, or the hooks, and returns what it printed,
// trimmed.
func git(dir string, args ...string) (string, error) {
	pre := []string{"-C", dir, "-c", "rerere.enabled=false", "-c", "core.hooksPath=" + os.DevNull,
		"-c", "user.name=overlap", "-c", "user.email=overlap@localhost"}
	cmd := exec.Command("git", append(pre, args...)...)
	var out, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return out.String(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func (r report) String() string {
	var b strings.Builder
	if len(r.base) > 0 {
		fmt.Fprintf(&b, "This pull request conflicts with the base in %s: merge the base in.\n", strings.Join(r.base, ", "))
		return b.String()
	}
	for _, c := range r.others {
		fmt.Fprintf(&b, "This pull request conflicts with %s in %s.\n", c.name, strings.Join(c.files, ", "))
	}
	if len(r.others) > 0 {
		b.WriteString("Change it so they don't touch the same lines, or wait for the other to merge and merge the base in.\n")
	}
	if f := r.fail; f != nil {
		fmt.Fprintf(&b, "This pull request merged with all the others open fails %s", f.step)
		switch len(f.culprits) {
		case 0:
			if f.own {
				b.WriteString(", and fails it without them too")
			}
		case 1:
			fmt.Fprintf(&b, ", which it passes without %s", f.culprits[0])
		default:
			fmt.Fprintf(&b, ", which it passes without %s", strings.Join(f.culprits, " or "))
		}
		b.WriteString(":\n\n")
		for _, l := range strings.Split(f.out, "\n") {
			fmt.Fprintf(&b, "    %s\n", l)
		}
		b.WriteString("\nChange it so they pass together, or wait for the other to merge and merge the base in.\n")
	}
	fmt.Fprintf(&b, "It merges with %d other open pull requests.\n", r.merged)
	if len(r.ignored) > 0 {
		fmt.Fprintf(&b, "Left out of the set, since they fail without it: %s.\n", strings.Join(r.ignored, ", "))
	}
	if len(r.left) > 0 {
		fmt.Fprintf(&b, "Left out of the set, since they don't merge with the others in it: %s.\n", strings.Join(r.left, ", "))
	}
	if r.onBase != "" {
		fmt.Fprintf(&b, "The set failed %s, which the base fails too, without any pull request: the base's own checks tell why.\n", r.onBase)
	}
	if r.alone != "" {
		fmt.Fprintf(&b, "It fails %s on its own, so it wasn't built with them: its own checks tell why.\n", r.alone)
	} else if r.built > 0 && r.fail == nil {
		fmt.Fprintf(&b, "It was built once with the %d of them that merge with it, and passed.\n", r.built)
	}
	return b.String()
}
