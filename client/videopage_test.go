package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/grafana/sobek"
)

// pageLogic runs public/video.js without a document, which defines only
// mvLogic, and returns a function that evaluates an expression of it and
// decodes what it gives into out.
func pageLogic(t *testing.T) func(expr string, out any) {
	t.Helper()
	src, err := os.ReadFile("../public/video.js")
	if err != nil {
		t.Fatal(err)
	}
	vm := sobek.New()
	if _, err := vm.RunScript("video.js", string(src)); err != nil {
		t.Fatal(err)
	}
	return func(expr string, out any) {
		t.Helper()
		v, err := vm.RunString("JSON.stringify(" + expr + ")")
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if err := json.Unmarshal([]byte(v.String()), out); err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
	}
}

// TestPageFetchesWhatPlaysNext has the music video's page fetch the parts
// of the picture that play next, ahead of what shows by half a minute at
// most, and none it holds.
func TestPageFetchesWhatPlaysNext(t *testing.T) {
	eval := pageLogic(t)
	// Twelve parts of five seconds: [time, duration, first byte, last byte].
	const parts = `Array.from({length: 12}, (_, i) => [5 * i, 5, 1000 * i, 1000 * i + 999])`
	for _, c := range []struct {
		name   string
		ranges string
		t      float64
		skip   string
		want   int
	}{
		{"nothing held", `[]`, 0, "", 0},
		{"the first two held", `[[0, 10]]`, 0, "", 2},
		{"held to half a minute ahead", `[[0, 35]]`, 0, "", -1},
		{"held to just short of it", `[[0, 31]]`, 0, "", 6},
		{"after a seek", `[[0, 10]]`, 32, "", 6},
		{"in the middle of a part not held", `[[0, 10]]`, 12, "", 2},
		{"late in a part held up to now", `[[0, 14.5]]`, 14, "", 3},
		{"a gap ahead", `[[0, 10], [15, 40]]`, 1, "", 2},
		{"a part left out", `[]`, 0, "(i) => i === 0", 1},
		{"past the end", `[]`, 60, "", -1},
		{"near the end", `[[0, 57]]`, 50, "", 11},
	} {
		skip := "undefined"
		if c.skip != "" {
			skip = c.skip
		}
		var got int
		eval("mvLogic.nextPart("+parts+", "+c.ranges+", "+jsNum(c.t)+", mvLogic.AHEAD, "+skip+")", &got)
		if got != c.want {
			t.Errorf("%s: part %d, want %d", c.name, got, c.want)
		}
	}
	var before float64
	for _, c := range []struct {
		ranges string
		t      float64
		want   float64
	}{
		{`[[0, 50]]`, 40, 10},
		{`[[0, 50]]`, 30, 0},
		{`[[9.5, 50]]`, 40, 0},
		{`[]`, 40, 0},
	} {
		eval("mvLogic.stale("+c.ranges+", "+jsNum(c.t)+", mvLogic.BEHIND)", &before)
		if before != c.want {
			t.Errorf("held %s at %v: drops before %v, want %v", c.ranges, c.t, before, c.want)
		}
	}
}

// TestPageFollowsTheSound keeps the picture in time with the time the Go
// side sends, which moves on from when it was read while the sound plays.
func TestPageFollowsTheSound(t *testing.T) {
	eval := pageLogic(t)
	var at float64
	for _, c := range []struct {
		clock string
		now   float64
		want  float64
	}{
		{`{at: 10, sentAt: 1000, playing: true}`, 1500, 10.5},
		{`{at: 10, sentAt: 1000, playing: false}`, 1500, 10},
		{`{at: 10, sentAt: 1000, playing: true}`, 900, 10},
		// At the sound's speed: half a second at 1.5× is 0.75 s of it.
		{`{at: 10, sentAt: 1000, playing: true, rate: 1.5}`, 1500, 10.75},
		{`{at: 10, sentAt: 1000, playing: false, rate: 1.5}`, 1500, 10},
	} {
		eval("mvLogic.target("+c.clock+", "+jsNum(c.now)+")", &at)
		if at != c.want {
			t.Errorf("%s at %v: %v, want %v", c.clock, c.now, at, c.want)
		}
	}
	type fix struct {
		Seek bool
		Rate float64
	}
	for _, c := range []struct {
		d    float64
		want fix
	}{
		{0.5, fix{true, 1}},
		{-0.4, fix{true, 1}},
		{0.1, fix{false, 0.95}},  // ahead: slower
		{-0.1, fix{false, 1.05}}, // behind: faster
		{0.3, fix{false, 0.92}},  // at most 8%
		{-0.3, fix{false, 1.08}},
		{0.01, fix{false, 1}},
		{-0.02, fix{false, 1}},
	} {
		var got fix
		eval("mvLogic.correction("+jsNum(c.d)+")", &got)
		if got != c.want {
			t.Errorf("%v ahead: %+v, want %+v", c.d, got, c.want)
		}
	}
}

// TestPageKnowsWhenAFrameShows has the page follow the sound at the time a
// frame shows, as the web view tells it, or now where that is on another
// clock, as WebKit's is on a Mac: the sound's time would stand still between
// two syncs, and the picture jump after it.
func TestPageKnowsWhenAFrameShows(t *testing.T) {
	eval := pageLogic(t)
	const perf, wall = 5000, 1798636800000
	for _, c := range []struct {
		name     string
		expected string
		want     float64
	}{
		{"in a frame's time", "5016", wall + 16},
		{"a frame ago", "4984", wall - 16},
		{"a second ago, told late by a busy web view", "4000", wall - 1000},
		{"7.9 days ago, as on a Mac", "5000 - 680921508", wall},
		{"days ahead", "5000 + 680921508", wall},
		{"on the epoch's clock", "1798636800016", wall},
		{"not told", "undefined", wall},
	} {
		var got float64
		eval("mvLogic.shownAt("+c.expected+", "+jsNum(perf)+", "+jsNum(wall)+")", &got)
		if got != c.want {
			t.Errorf("%s: shows at %.0f, want %.0f", c.name, got, c.want)
		}
	}

	// The sound moves on with every frame between two syncs, on any clock.
	const at, frame = 100, 40
	for _, off := range []string{"0", "-680921508", "680921508"} {
		for i := range 7 {
			ms := jsNum(float64(i * frame))
			var got float64
			eval("mvLogic.target({at: 100, playing: true, sentAt: "+jsNum(wall)+", rate: 1}, mvLogic.shownAt("+jsNum(perf)+" + "+ms+" + "+off+", "+jsNum(perf)+" + "+ms+", "+jsNum(wall)+" + "+ms+"))", &got)
			if want := at + float64(i*frame)/1000; math.Abs(got-want) > 0.001 {
				t.Errorf("a clock %s ms off: frame %d follows the sound at %.3f, want %.3f", off, i, got, want)
			}
		}
	}
}

// videoBrowser is a browser for public/video.js: a video that plays while
// time passes, by pass(ms), at 25 frames a second, 4 timeupdates a second.
// frames says how it tells of them: "told", as Chromium does, "days off",
// on another clock, as WebKit does on a Mac, "never", though it has the
// call, as WebKitGTK does, or "none", without it. stuck keeps showing one.
// The computer slept for a minute, which performance.now() didn't count.
const videoBrowser = `
let T = 5000, shows = [], every = [], total = 0, stuck = false, rate = 1, changes = 0, slept = 60000;
const EPOCH = 1798636800000, on = {};
Date.now = () => EPOCH + T + slept;
const performance = { timeOrigin: EPOCH, now: () => T };
const video = {
	get playbackRate() { return rate; }, set playbackRate(r) { if (r !== rate) changes++; rate = r; },
	currentTime: 0, paused: true, seeking: false, readyState: 4, videoWidth: 0, style: {},
	buffered: { length: 1, start: () => 0, end: () => 1000 },
	addEventListener: (name, f) => (on[name] ||= []).push(f), removeAttribute() {}, load() {},
	play() { this.paused = false; return Promise.resolve(); }, pause() { this.paused = true; },
	getVideoPlaybackQuality: () => ({ totalVideoFrames: total }),
};
if (frames !== "none") video.requestVideoFrameCallback = (f) => shows.push(f);
const document = { hidden: false, addEventListener: video.addEventListener, querySelector: (s) => (s === "video" ? video : { style: {} }) };
const console = { error() {} };
const URL = { createObjectURL: () => "blob:", revokeObjectURL() {} };
class AbortController { abort() {} }
class Source { addEventListener(name, f) { if (name !== "error") Promise.resolve().then(f); } removeEventListener() {} }
class SourceBuffer extends Source { updating = false; buffered = video.buffered; appendBuffer() {} }
class MediaSource extends Source { addSourceBuffer() { return new SourceBuffer(); } }
const window = { MediaSource };
const fetch = async () => ({ ok: true, blob: async () => ({}), arrayBuffer: async () => ({}) });
const setInterval = (f) => every.push(f);
const setTimeout = () => {};
function pass(ms) {
	for (const end = T + ms; T < end; ) {
		T += 40;
		if (video.paused) continue;
		video.currentTime += 0.04 * video.playbackRate;
		if (!stuck) {
			total++;
			const meta = { mediaTime: video.currentTime, expectedDisplayTime: T - (frames === "days off" ? 680921508 : 0) };
			if (frames !== "never") for (const f of shows.splice(0)) f(T, meta);
		}
		if (T % 240 === 0) for (const f of on.timeupdate) f();
		if (T % 1000 === 0) for (const f of every) f();
	}
}
`

// TestPagePlaysInEveryWebView has the page keep a video with the sound, at any
// speed and once the computer slept, and loop a clip until it shows no new
// frame, however the web view tells of the frames it shows. One that never
// does keeps the sound's rate: WebKitGTK empties its player at each change.
func TestPagePlaysInEveryWebView(t *testing.T) {
	src, err := os.ReadFile("../public/video.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		frames       string
		speed, ahead float64 // the sound's speed, and seconds ahead of the picture
		far          float64 // the seconds between them at most, once they met
	}{
		{"told", 1, 0.2, 0.06},
		{"told", 1.5, 0.2, 0.06},
		{"days off", 1, 0.2, 0.06},
		{"days off", 1.5, 0.2, 0.06},
		{"none", 1, 0.2, 0.06},
		{"none", 1.5, 0.2, 0.06},
		{"never", 1, 0.2, 0.3},
		{"never", 1.5, 0.2, 0.3},
		{"never", 1, 2, 0.3},
		{"never", 1.5, 2, 0.3},
	} {
		t.Run(fmt.Sprintf("%s at %g, %g s ahead", c.frames, c.speed, c.ahead), func(t *testing.T) {
			vm := sobek.New()
			run := func(js string) sobek.Value {
				t.Helper()
				v, err := vm.RunString(js)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			frames, _ := json.Marshal(c.frames)
			run("const frames = " + string(frames) + ", speed = " + jsNum(c.speed) + ", ahead = " + jsNum(c.ahead) + ";" + videoBrowser)
			run(string(src))

			// The Go side tells the sound's time every quarter of a second.
			run(`let far = 0;
				const start = T, sound = () => ahead + (speed * (T - start)) / 1000;
				function follow(ms) {
					for (const end = T + ms; T < end; ) {
						mv.sync({ at: sound(), sentAt: Date.now(), playing: true, active: true, rate: speed });
						for (let i = 0; i < 6; i++) {
							pass(40);
							far = Math.max(far, Math.abs(video.currentTime - sound()));
						}
					}
				}
				mv.load({ src: "a?1", mime: "", init: 1, segments: [], duration: 100 }); 0`)
			run("follow(8000); far = 0; follow(4000)")
			if far := run("far").ToFloat(); far > c.far {
				t.Errorf("the picture is up to %.0f ms from the sound, want %.0f at most", far*1000, c.far*1000)
			}
			if changes, want := run("changes").ToInteger(), int64(c.speed*2-2); c.frames == "never" && changes != want {
				t.Errorf("the rate changed %d times, want %d", changes, want)
			}
			run("slept += 3600000; for (const f of on.visibilitychange) f(); pass(400)")
			if gap := run("Math.abs(video.currentTime - sound())").ToFloat(); gap > c.far+0.1 {
				t.Errorf("the picture is %.0f s from the sound as the computer wakes", gap)
			}

			// It tells of no frame of the clip, though it may have of the video's.
			run(`shows = { push() {}, splice: () => [] }; mv.load({ src: "b?1", loop: true }); 0`)
			run(`mv.sync({ at: 0, sentAt: Date.now(), playing: true, active: true }); pass(12000)`)
			if failed := run("mv.status().failed").String(); failed != "" {
				t.Errorf("a clip that loops failed: %s", failed)
			}
			run("stuck = true; pass(8000)")
			if run("mv.status().failed").String() == "" {
				t.Error("a clip that shows no new frame plays on")
			}
		})
	}
}

func jsNum(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
