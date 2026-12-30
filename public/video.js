// The picture of a music video, which MixMusic's now playing page shows in
// place of the cover, muted: public/video.html loads this in a web view
// of the main window. MixMusic plays the sound in its own engine, and the
// Go side (video.go, in client/) tells this page the engine's
// time a few times a second, which the picture follows, nudging its rate,
// or seeking when it is far off.
//
// The picture comes through Media Source Extensions, a part of the stream
// at a time, from MixMusic's proxy at the stream scheme: a <video> can't
// play the stream scheme itself, as WebView2 gets a scheme's responses
// only once they are whole, and WebKitGTK plays no media of a custom
// scheme. The page holds about AHEAD seconds of the picture ahead of what
// shows, and fetches nothing while the sound is paused or the page isn't
// shown.
//
// In its loop mode, the page plays the clip of an album's moving cover
// (movingclip.go, in client/): fetched whole from the proxy, as a
// blob, it loops muted, cut to fill the square, follows no clock, and
// pauses with the sound. A clip that shows no new frame for STALL seconds
// while it plays has failed, which the Go side hears.
//
// Without a document, as in MixMusic's tests, it only defines mvLogic: the
// parts of it that decide, which take no browser.
(function (root) {
  "use strict";

  /** AHEAD is how many seconds of the picture the page holds ahead of what shows. */
  const AHEAD = 30;
  /** BEHIND is how many seconds it keeps behind what shows, for a seek back. */
  const BEHIND = 30;
  /** JUMP is how far, in seconds, the picture may be from the sound before it seeks. */
  const JUMP = 0.3;
  /** NEAR is how close, in seconds, the picture must be to the sound to play at its own rate. */
  const NEAR = 0.025;
  /** TRIES is how many times a part is fetched before the picture gives up. */
  const TRIES = 3;
  /** DRIFT_WINDOW is how many seconds of the drift drift() tells of. */
  const DRIFT_WINDOW = 5;
  /** NOWISH is how far from now, in milliseconds, a frame's time, or the sound's, may be for the page to follow it. */
  const NOWISH = 2000;
  /** STALL is how many seconds a clip that loops may play without a new frame. */
  const STALL = 5;

  /** covered tells whether ranges, [start, end] pairs in seconds, hold time t. */
  function covered(ranges, t) {
    for (const [start, end] of ranges) {
      if (t >= start && t < end) return true;
    }
    return false;
  }

  /**
   * nextPart returns the index of the next of parts, [time, duration, first
   * byte, last byte], to fetch: the first of those that play from time t
   * on, up to ahead seconds after it, that ranges don't hold, or -1. The
   * part playing at t counts as held when t is; the others, when their
   * middle is. skip, when given, leaves a part out.
   */
  function nextPart(parts, ranges, t, ahead, skip) {
    for (let i = 0; i < parts.length; i++) {
      const time = parts[i][0];
      const end = time + parts[i][1];
      if (end <= t) continue;
      if (time > t + ahead) break;
      if (skip && skip(i)) continue;
      const probe = Math.min(Math.max(time + (end - time) / 2, t), end - 0.001);
      if (!covered(ranges, probe)) return i;
    }
    return -1;
  }

  /**
   * target returns where the picture is to be at now, in milliseconds since
   * the epoch, of clock: the sound's time, at, in seconds, which the Go
   * side read at sentAt, in milliseconds since the epoch, and moving on
   * from there while it plays, at its rate, 1 when it has none.
   */
  function target(clock, now) {
    if (!clock.playing) return clock.at;
    return clock.at + (Math.max(0, now - clock.sentAt) / 1000) * (clock.rate || 1);
  }

  /**
   * shownAt returns when a frame shows, in milliseconds since the epoch:
   * expected is what the web view tells, on performance.now()'s clock, which
   * reads perf at the time wall. WebKit on a Mac tells it on another clock,
   * days off, by which the sound would stand still between two syncs and the
   * picture jump after it: such a frame shows now.
   */
  function shownAt(expected, perf, wall) {
    const wait = expected - perf;
    return Math.abs(wait) <= NOWISH ? wall + wait : wall;
  }

  /**
   * correction returns how the picture closes the gap d, the seconds it
   * runs ahead of the sound, behind when negative: it seeks when far off,
   * else plays a little slower or faster, up to 8%, to catch up in about
   * two seconds.
   */
  function correction(d) {
    const off = Math.abs(d);
    if (off > JUMP) return { seek: true, rate: 1 };
    if (off > NEAR) return { seek: false, rate: Math.min(1.08, Math.max(0.92, 1 - d / 2)) };
    return { seek: false, rate: 1 };
  }

  /**
   * stale returns the time before which the page drops what it holds,
   * ranges, at time t: what lies more than behind seconds back, once a
   * second of it does; 0 when not.
   */
  function stale(ranges, t, behind) {
    const before = t - behind;
    return ranges.length > 0 && ranges[0][0] < before - 1 ? before : 0;
  }

  /**
   * stalled tells whether a clip that loops failed at now, in milliseconds:
   * it played since frameAt, when its last frame showed or it started
   * playing, for more than STALL seconds.
   */
  function stalled(frameAt, now) {
    return frameAt > 0 && now - frameAt > STALL * 1000;
  }

  /**
   * sameVideo tells whether the streams at a and b are of one video, at
   * sizes that may differ, as on a display of another scale.
   */
  function sameVideo(a, b) {
    return a.split("?")[0] === b.split("?")[0];
  }

  const logic = { covered, nextPart, target, shownAt, correction, stale, stalled, sameVideo, AHEAD, BEHIND, JUMP, NEAR, STALL };
  if (typeof document === "undefined") {
    root.mvLogic = logic;
    return;
  }

  const video = document.querySelector("video");
  video.muted = true;
  /** tells is set where the web view can tell of each frame it shows: older WebKit can't, and WebKitGTK may never do. */
  const tells = "requestVideoFrameCallback" in video;
  /** told is set once it did. */
  let told = false;
  /** still holds the last frame of a stream over the picture, while another of the same video loads. */
  const still = document.querySelector("canvas");
  /**
   * cur is the picture the page plays: desc, as the Go side gives it
   * (src, mime, init, segments, duration), its MediaSource and
   * SourceBuffer, ready once that took the initialization segment, and
   * the fetch under way.
   */
  let cur = null;
  /**
   * clock is the sound's time, and the rate it moves at, as the last sync told
   * it, stamped by the computer's clock: Date.now()'s. performance.now() may
   * stop while the computer sleeps.
   */
  let clock = { at: 0, sentAt: 0, playing: false, rate: 1 };
  /** active is set while the Go side shows the picture. */
  let active = false;
  let pumping = false;
  let pumpAgain = false;
  /** tries counts the fetches of each part of cur since the last seek. */
  let tries = new Map();
  /** drifts are the drift of the frames shown lately, [when, |drift|]. */
  let drifts = [];

  const now = () => performance.timeOrigin + performance.now();
  /** heard tells whether clock is of late: one from before the computer slept would send the picture far ahead of the sound. */
  const heard = () => Math.abs(Date.now() - clock.sentAt) <= NOWISH;
  const wanted = () => cur !== null && cur.ready && !cur.failed && active && clock.playing && !document.hidden;
  const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

  /** buffered returns what the SourceBuffer of c holds, as [start, end] pairs. */
  function buffered(c) {
    const out = [];
    if (!c.sb) return out;
    const b = c.sb.buffered;
    for (let i = 0; i < b.length; i++) out.push([b.start(i), b.end(i)]);
    return out;
  }

  /** settled resolves once the SourceBuffer of c is done with what it does. */
  function settled(c) {
    return new Promise((resolve, reject) => {
      if (!c.sb.updating) return resolve();
      const done = () => {
        c.sb.removeEventListener("updateend", done);
        c.sb.removeEventListener("error", failed);
        resolve();
      };
      const failed = () => {
        c.sb.removeEventListener("updateend", done);
        c.sb.removeEventListener("error", failed);
        reject(new Error("the picture's data doesn't decode"));
      };
      c.sb.addEventListener("updateend", done);
      c.sb.addEventListener("error", failed);
    });
  }

  /** get fetches bytes from to to of the stream of c. */
  async function get(c, from, to) {
    c.fetching = new AbortController();
    try {
      const res = await fetch(c.desc.src + "&range=" + from + "-" + to, { signal: c.fetching.signal });
      if (!res.ok) throw new Error("MixMusic's proxy answered HTTP " + res.status);
      return await res.arrayBuffer();
    } finally {
      c.fetching = null;
    }
  }

  /** append appends data to the SourceBuffer of c, once it is free. */
  async function append(c, data) {
    await settled(c);
    if (cur !== c) return;
    c.sb.appendBuffer(data);
    await settled(c);
  }

  /** drop drops what the SourceBuffer of c holds before time t. */
  async function drop(c, t) {
    await settled(c);
    if (cur !== c) return;
    c.sb.remove(0, t);
    await settled(c);
  }

  /** stop gives up the fetch of c under way, if any. */
  function stop(c) {
    if (c && c.fetching) c.fetching.abort();
  }

  /**
   * freeze draws the frame that shows on still, and shows it, telling
   * whether it could: what shows while the next stream loads.
   */
  function freeze() {
    if (video.readyState < 2 || !video.videoWidth) return false;
    still.width = video.videoWidth;
    still.height = video.videoHeight;
    try {
      still.getContext("2d").drawImage(video, 0, 0);
    } catch {
      return false;
    }
    still.style.filter = video.style.filter;
    still.hidden = false;
    return true;
  }

  /**
   * load starts playing the picture desc tells of, in place of cur's. When
   * it is of the video that showed, at another size, its last frame stays
   * until the first of desc's, and the page tells it shown meanwhile.
   */
  function load(desc) {
    if (desc.loop) {
      loadLoop(desc);
      return;
    }
    const kept = cur !== null && !cur.loop && cur.shown && !cur.failed && sameVideo(cur.desc.src, desc.src) && freeze();
    if (!kept) still.hidden = true;
    unload();
    const ms = new MediaSource();
    const c = { desc, ms, sb: null, ready: false, fetching: null, failed: "", shown: false, still: kept };
    cur = c;
    tries = new Map();
    drifts = [];
    video.playbackRate = 1;
    video.src = URL.createObjectURL(ms);
    (async () => {
      await new Promise((resolve) => ms.addEventListener("sourceopen", resolve, { once: true }));
      URL.revokeObjectURL(video.src);
      if (cur !== c) return;
      ms.duration = desc.duration;
      c.sb = ms.addSourceBuffer(desc.mime);
      const init = await get(c, 0, desc.init - 1);
      if (cur !== c) return;
      await append(c, init);
      c.ready = true;
      hold();
    })().catch((e) => fail(c, e));
  }

  /**
   * loadLoop starts looping the clip desc tells of, in place of cur's: the
   * whole of it, fetched as a blob, which every web view plays.
   */
  function loadLoop(desc) {
    still.hidden = true;
    unload();
    const c = { desc, ms: null, sb: null, ready: false, fetching: null, failed: "", shown: false, loop: true, url: "", frameAt: 0 };
    cur = c;
    tries = new Map();
    drifts = [];
    video.loop = true;
    video.playbackRate = 1;
    video.style.objectFit = "cover";
    (async () => {
      c.fetching = new AbortController();
      let blob;
      try {
        const res = await fetch(desc.src, { signal: c.fetching.signal });
        if (!res.ok) throw new Error("MixMusic's proxy answered HTTP " + res.status);
        blob = await res.blob();
      } finally {
        c.fetching = null;
      }
      if (cur !== c) return;
      c.url = URL.createObjectURL(blob);
      video.src = c.url;
      c.ready = true;
      hold();
    })().catch((e) => fail(c, e));
  }

  /** unload stops playing cur, and drops it. */
  function unload() {
    const c = cur;
    if (!c) return;
    cur = null;
    stop(c);
    video.pause();
    video.removeAttribute("src");
    video.load();
    if (c.url) URL.revokeObjectURL(c.url);
    video.loop = false;
    video.style.objectFit = "";
  }

  /** fail gives up the picture of c, telling the Go side why when it asks. */
  function fail(c, e) {
    if (cur !== c || (e && e.name === "AbortError")) return;
    c.failed = (e && e.message) || "the picture couldn't play";
    still.hidden = true;
    stop(c);
    video.pause();
    console.error("mixmusic: the picture:", c.failed);
  }

  /**
   * pump fetches the parts of c that play next, while the picture plays:
   * one at a time, about AHEAD seconds ahead of what shows, dropping what
   * lies more than BEHIND seconds back.
   */
  async function pump(c) {
    if (pumping) {
      pumpAgain = true;
      return;
    }
    if (cur !== c || !c.ready) return;
    pumping = true;
    try {
      while (cur === c && wanted()) {
        const t = video.currentTime;
        const before = stale(buffered(c), t, BEHIND);
        if (before > 0) {
          await drop(c, before);
          continue;
        }
        const i = nextPart(c.desc.segments, buffered(c), t, AHEAD, (i) => (tries.get(i) || 0) >= TRIES);
        if (i < 0) break;
        const n = (tries.get(i) || 0) + 1;
        tries.set(i, n);
        const [, , from, to] = c.desc.segments[i];
        try {
          const data = await get(c, from, to);
          if (cur !== c) break;
          await append(c, data);
        } catch (e) {
          if (e.name === "AbortError" || cur !== c) break;
          if (e.name === "QuotaExceededError") {
            // Full: drop more of what lies behind, and try again.
            await drop(c, Math.max(0, video.currentTime - 2));
            tries.set(i, n - 1);
            continue;
          }
          if (n >= TRIES) throw e;
          await sleep(1000 * n);
        }
      }
    } catch (e) {
      fail(c, e);
    } finally {
      pumping = false;
      if (pumpAgain) {
        pumpAgain = false;
        if (cur) setTimeout(() => pump(cur), 0);
      }
    }
  }

  /** seek moves the picture to t, giving up a fetch for elsewhere. */
  function seek(t) {
    if (!cur) return;
    stop(cur);
    tries = new Map();
    video.currentTime = Math.max(0, t);
  }

  /** hold plays the picture, or pauses it at the sound's time, as clock says. */
  function hold() {
    if (!cur || !cur.ready) return;
    if (cur.loop) {
      holdLoop(cur);
      return;
    }
    if (!wanted()) {
      stop(cur);
      if (!video.paused) video.pause();
      // A paused sound that moved, as by a seek, moves the picture there,
      // if it holds that time: nothing is fetched while it's paused.
      if (!clock.playing && Math.abs(video.currentTime - clock.at) > 2 * NEAR && covered(buffered(cur), clock.at)) {
        video.currentTime = clock.at;
      }
      return;
    }
    // While it seeks, the part it seeks to loads: seeking on would give up
    // that fetch, and a slow one would never end, as on a stream of more
    // pixels (#764).
    const t = target(clock, Date.now());
    if (!video.seeking && heard() && Math.abs(video.currentTime - t) > JUMP) seek(t);
    // Until a frame tells, adjust doesn't run: the sound's own rate, set
    // once, as each change of it empties WebKitGTK's player.
    if (tells && !told && Math.abs(video.playbackRate - clock.rate) > 0.001) video.playbackRate = clock.rate;
    if (video.paused) video.play().catch(() => {});
    pump(cur);
  }

  /**
   * holdLoop plays the clip of c while the Go side shows it and the sound
   * plays, from when it was paused, and pauses it else: no clock to follow.
   */
  function holdLoop(c) {
    if (!wanted()) {
      c.frameAt = 0;
      if (!video.paused) video.pause();
      return;
    }
    if (c.frameAt === 0) c.frameAt = now();
    if (video.paused) video.play().catch(() => {});
  }

  /** watchLoop fails a clip that shows no new frame while it plays. */
  function watchLoop() {
    const c = cur;
    if (c && c.loop && c.ready && !c.failed && wanted() && stalled(c.frameAt, now())) {
      fail(c, new Error("the clip showed no new frame for " + STALL + " seconds"));
    }
  }
  setInterval(watchLoop, 1000);

  /**
   * adjust closes the gap d by which the picture runs ahead of the sound, at
   * t: around the sound's rate, as it plays faster or slower.
   */
  function adjust(d, t) {
    if (video.seeking || !heard()) return;
    const c = correction(d);
    const rate = c.rate * clock.rate;
    if (c.seek) {
      seek(t);
    } else if (video.playbackRate !== rate) {
      video.playbackRate = rate;
    }
    const at = now();
    drifts.push([at, Math.abs(d)]);
    while (drifts.length && drifts[0][0] < at - DRIFT_WINDOW * 1000) drifts.shift();
  }

  /** counted is how many frames the web view had shown when newFrames last asked. */
  let counted = 0;

  /** newFrames tells whether the web view counts more frames than when last asked, or doesn't count them. */
  function newFrames() {
    if (!video.getVideoPlaybackQuality) return true;
    const n = video.getVideoPlaybackQuality().totalVideoFrames;
    const more = n !== counted;
    counted = n;
    return more;
  }

  /** onFrame follows the sound at each frame of the picture shown. */
  function onFrame(_, meta) {
    video.requestVideoFrameCallback(onFrame);
    told = true;
    if (!cur) return;
    cur.shown = true;
    still.hidden = true;
    if (cur.loop) {
      if (cur.frameAt > 0) cur.frameAt = now();
      return;
    }
    if (!wanted()) return;
    const t = target(clock, shownAt(meta.expectedDisplayTime, performance.now(), Date.now()));
    adjust(meta.mediaTime - t, t);
  }

  if (tells) video.requestVideoFrameCallback(onFrame);
  // Without it, a few times a second, less closely. A web view that has it
  // and never tells keeps its rate, and hold alone keeps the picture with
  // the sound: closing a gap by the rate would cost WebKitGTK more.
  video.addEventListener("timeupdate", () => {
    if (!cur) return;
    if (cur.loop) {
      if (cur.frameAt > 0 && newFrames()) cur.frameAt = now();
    } else if (!tells && wanted()) {
      const t = target(clock, Date.now());
      adjust(video.currentTime - t, t);
    }
  });
  video.addEventListener("loadeddata", () => {
    if (!cur) return;
    cur.shown = true;
    still.hidden = true;
  });
  video.addEventListener("timeupdate", () => {
    if (cur && !cur.loop && wanted()) pump(cur);
  });
  video.addEventListener("error", () => {
    if (cur && video.error) fail(cur, new Error(video.error.message || "the picture doesn't decode (" + video.error.code + ")"));
  });
  document.addEventListener("visibilitychange", hold);

  /** drift tells how far the picture was from the sound over the last seconds, in milliseconds. */
  function drift() {
    if (drifts.length === 0) return { max: 0, mean: 0, frames: 0 };
    let max = 0;
    let sum = 0;
    for (const [, d] of drifts) {
      max = Math.max(max, d);
      sum += d;
    }
    return { max: Math.round(max * 1000), mean: Math.round((sum / drifts.length) * 1000), frames: drifts.length };
  }

  /**
   * status tells the Go side how the picture is: shown once its first
   * frame showed, or while the last frame of the stream before stays.
   */
  function status() {
    return {
      src: cur ? cur.desc.src : "",
      shown: cur !== null && (cur.shown || cur.still) && !cur.failed,
      failed: cur ? cur.failed : "",
      drift: drift(),
    };
  }

  /**
   * codecs returns the families of the codecs this web view plays the
   * picture in through Media Source Extensions, in the order MixMusic
   * prefers them: those it decodes in hardware first, then VP9, whose
   * streams are smaller for the same picture, then H.264. AV1 isn't among
   * them: without hardware to decode it, it takes several times the CPU.
   */
  async function codecs() {
    if (!window.MediaSource) return [];
    // The types of YouTube's streams, and the same in full, which Media
    // Capabilities wants: it takes no "vp9".
    const kinds = [
      ["vp9", 'video/webm; codecs="vp9"', 'video/webm; codecs="vp09.00.21.08"'],
      ["avc1", 'video/mp4; codecs="avc1.4D401E"', 'video/mp4; codecs="avc1.4D401E"'],
    ];
    const found = [];
    for (const [family, type, exact] of kinds) {
      if (!MediaSource.isTypeSupported(type)) continue;
      let efficient = 0;
      try {
        const info = await navigator.mediaCapabilities.decodingInfo({
          type: "media-source",
          video: { contentType: exact, width: 640, height: 360, bitrate: 600000, framerate: 30 },
        });
        efficient = info.supported && info.powerEfficient ? 1 : 0;
      } catch {
        // It plays; how well isn't known.
      }
      found.push({ family, efficient });
    }
    found.sort((a, b) => b.efficient - a.efficient);
    return found.map((c) => c.family);
  }

  /**
   * mv is what the Go side calls. load plays a picture, or loops a clip
   * when its desc says loop, sync tells the sound's time, the rate it
   * moves at and whether the picture shows ({at, sentAt, playing, active,
   * filter, rate}), clear stops; each returns status().
   */
  root.mv = {
    codecs,
    load(desc) {
      load(desc);
      return status();
    },
    sync(s) {
      clock = { at: s.at, sentAt: s.sentAt, playing: !!s.playing, rate: s.rate > 0 ? s.rate : 1 };
      active = !!s.active;
      video.style.filter = s.filter || "";
      hold();
      return status();
    },
    clear() {
      still.hidden = true;
      unload();
      return status();
    },
    status,
  };
})(this);
