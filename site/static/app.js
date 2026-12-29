// The MixMusic site: the working player in the hero, feature tabs, the
// video's chapters, the gallery of layouts and themes, and
// download buttons named for the visitor's system. Every download is a
// file of the latest release on GitHub.
(() => {
  "use strict";

  const REPO = "fzn0x/mixmusic";
  // The page in another language is a folder down (tools/sitefinish):
  // its root, "../", leads the addresses of the assets set here.
  const ROOT = document.documentElement.dataset.root || "";
  // The words set here, in the page's language (partials/theme.html).
  const text = window.mmText || ((key, english, vars = {}) => english.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? vars[k] : m)));
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  const ua = navigator.userAgent;
  const platform = navigator.userAgentData?.platform || navigator.platform || ua;
  const mac = /Mac/.test(platform) && !/iPhone|iPad/.test(ua);

  // The app bar rises once the page scrolls under it.
  const appbar = $("[data-appbar]");
  const raise = () => appbar.classList.toggle("is-raised", scrollY > 8);
  addEventListener("scroll", raise, { passive: true });
  raise();

  // The bar's labels stay on one line inside it in every language. How wide
  // they are depends on the language and the fonts, so the widths at which
  // they no longer fit are measured, not set: where they don't, the GitHub
  // button keeps its star and count (is-compact), and then the sections'
  // links go (is-tight), as on a phone. It runs again once the fonts are in,
  // and whenever the bar's width changes, with the window's. It watches
  // that width alone, which nothing it changes inside the bar can change,
  // so it can't set itself off. The star count has its room kept
  // (stars.css), so it doesn't move the bar's labels when it comes.
  const bar = $(".appbar-inner", appbar);
  const overflows = () => {
    const box = bar.getBoundingClientRect();
    const style = getComputedStyle(bar);
    const start = box.left + parseFloat(style.paddingLeft);
    const end = box.right - parseFloat(style.paddingRight);
    return [...bar.children].some((el) => {
      const r = el.getBoundingClientRect();
      return r.width > 0 && (r.left < start - 0.5 || r.right > end + 0.5);
    });
  };
  const fit = () => {
    appbar.classList.remove("is-compact", "is-tight");
    if (!overflows()) return;
    appbar.classList.add("is-compact");
    if (overflows()) appbar.classList.add("is-tight");
  };
  let width = -1;
  const refit = () => {
    if (bar.clientWidth === width) return;
    width = bar.clientWidth;
    fit();
  };
  refit();
  document.fonts?.ready.then(fit);
  if ("ResizeObserver" in window) new ResizeObserver(refit).observe(bar);
  else addEventListener("resize", refit);

  // Raised, the bar draws in to a pill as wide as what it holds
  // (styles.css): --pill-w is the bar's width then, in pixels, so that it
  // glides from 100% in every browser. It is what the bar shows, whose
  // widths the bar's own width doesn't change, so it fits the labels as
  // the bar above does, with the bar's padding around it; the pill is
  // drawn 10 px out from what it holds, and a window too narrow for it
  // gets a pill 12 px in from each side. It is measured again as the
  // window's width changes, the fonts come in, or the bar's fit hides or
  // shows something.
  const PILL_INSET = 10;
  const BREATH = 32;
  const pill = () => {
    const room = appbar.clientWidth;
    const style = getComputedStyle(bar);
    const pad = parseFloat(style.paddingInlineStart) || 0;
    const gap = parseFloat(style.columnGap) || 0;
    const most = room - 24 + 2 * (pad - PILL_INSET);
    let need = 2 * pad + BREATH + 2;
    let shown = 0;
    for (const el of bar.children) {
      if (!el.offsetWidth) continue;
      const s = getComputedStyle(el);
      // The brand's far margin is the room the bar spreads into: not its own.
      const margins = el.classList.contains("brand") ? 0 : parseFloat(s.marginInlineStart) + parseFloat(s.marginInlineEnd);
      need += el.offsetWidth + margins;
      shown++;
    }
    need += gap * Math.max(shown - 1, 0);
    appbar.style.setProperty("--pill-w", `${Math.ceil(Math.min(need, most))}px`);
  };
  let pillAsked = false;
  const askPill = () => {
    if (pillAsked) return;
    pillAsked = true;
    requestAnimationFrame(() => {
      pillAsked = false;
      pill();
    });
  };
  pill();
  document.fonts?.ready.then(askPill);
  if ("ResizeObserver" in window) new ResizeObserver(askPill).observe(appbar);
  if ("MutationObserver" in window) new MutationObserver(askPill).observe(appbar, { attributes: true, attributeFilter: ["class"] });

  // Two images stacked in one frame: the next one fades in over the shown
  // one once it has loaded, so the frame never flashes empty.
  function crossfader(first) {
    const second = first.cloneNode();
    second.classList.remove("is-shown");
    second.removeAttribute("fetchpriority");
    second.alt = "";
    second.setAttribute("aria-hidden", "true");
    let shown = first;
    let mounted = false;
    return (src, alt) => {
      if (!mounted) {
        first.after(second);
        mounted = true;
      }
      const next = shown === first ? second : first;
      next.src = src;
      const reveal = () => {
        next.alt = alt;
        next.removeAttribute("aria-hidden");
        next.classList.add("is-shown");
        shown.classList.remove("is-shown");
        shown.setAttribute("aria-hidden", "true");
        shown.alt = "";
        shown = next;
      };
      next.complete && next.naturalWidth ? reveal() : next.addEventListener("load", reveal, { once: true });
    };
  }

  // Feature tabs, with the keys of the tabs pattern: the arrows move
  // between tabs, Home and End go to the ends.
  const tabs = $("[data-tabs]");
  if (tabs) {
    const list = $$("[role=tab]", tabs);
    const show = crossfader($("[data-stage-img]", tabs));
    const select = (tab, focus) => {
      list.forEach((t) => {
        const on = t === tab;
        t.setAttribute("aria-selected", String(on));
        t.tabIndex = on ? 0 : -1;
        $(`#${t.getAttribute("aria-controls")}`).hidden = !on;
      });
      const panel = $(`#${tab.getAttribute("aria-controls")}`);
      tabs.style.setProperty("--glow", tab.dataset.accent);
      show(`${ROOT}assets/shots/${panel.dataset.shot}.webp`, panel.dataset.alt);
      if (focus) tab.focus();
    };
    list.forEach((tab, i) => {
      tab.addEventListener("click", () => select(tab));
      tab.addEventListener("keydown", (e) => {
        const to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: list.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        select(list[(to + list.length) % list.length], true);
      });
      // Warm the next screenshot on the way to it.
      const pre = new Image();
      tab.addEventListener("pointerenter", () => {
        pre.src = `${ROOT}assets/shots/${$(`#${tab.getAttribute("aria-controls")}`).dataset.shot}.webp`;
      }, { once: true });
    });
  }

  // The video: each chapter seeks it to its scene, and the
  // chapter of the scene playing lights up.
  const video = $("[data-walkthrough]");
  const chapterRow = $("[data-chapters]");
  if (video && chapterRow) {
    const chapters = $$("[data-at]", chapterRow);
    const starts = chapters.map((c) => Number(c.dataset.at));
    let chapter = 0;
    const mark = () => {
      let index = 0;
      starts.forEach((t, i) => {
        if (video.currentTime >= t) index = i;
      });
      if (index === chapter) return;
      chapter = index;
      chapters.forEach((c, i) => {
        c.classList.toggle("is-current", i === index);
        if (i === index) c.setAttribute("aria-current", "true");
        else c.removeAttribute("aria-current");
      });
    };
    chapters.forEach((c, i) =>
      c.addEventListener("click", () => {
        video.currentTime = starts[i];
        video.play().catch(() => {});
      }),
    );
    video.addEventListener("timeupdate", mark);
    video.addEventListener("seeked", mark);

    // The progress bar under it follows the video, and seeks it: a click
    // or a drag anywhere on the bar, or the arrows, Home and End.
    const scrub = $("[data-scrub]");
    const fill = $("[data-scrub-fill]");
    const clock = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;
    const time = $("[data-time]");
    const draw = () => {
      const total = video.duration || 80;
      fill.style.width = `${(100 * video.currentTime) / total}%`;
      time.textContent = `${clock(video.currentTime)} / ${clock(total)}`;
      scrub.setAttribute("aria-valuemax", String(Math.round(total)));
      scrub.setAttribute("aria-valuenow", String(Math.round(video.currentTime)));
      scrub.setAttribute("aria-valuetext", `${clock(video.currentTime)} of ${clock(total)}`);
    };
    const seekTo = (x) => {
      const r = scrub.getBoundingClientRect();
      video.currentTime = Math.min(Math.max((x - r.left) / r.width, 0), 1) * (video.duration || 80);
      draw();
    };
    video.addEventListener("timeupdate", draw);
    video.addEventListener("loadedmetadata", draw);

    // The round button and a click on the video play and pause it.
    const play = $("[data-play]", video.closest("section"));
    const toggle = () => (video.paused ? video.play().catch(() => {}) : video.pause());
    const state = () => {
      play.classList.toggle("is-playing", !video.paused);
      play.setAttribute("aria-label", video.paused ? text("video_play", "Play the video") : text("video_pause", "Pause the video"));
    };
    play.addEventListener("click", toggle);
    video.addEventListener("click", toggle);
    video.addEventListener("play", state);
    video.addEventListener("pause", state);
    scrub.addEventListener("pointerdown", (e) => {
      scrub.setPointerCapture(e.pointerId);
      seekTo(e.clientX);
      const move = (ev) => seekTo(ev.clientX);
      scrub.addEventListener("pointermove", move);
      scrub.addEventListener("pointerup", () => scrub.removeEventListener("pointermove", move), { once: true });
    });
    scrub.addEventListener("keydown", (e) => {
      const total = video.duration || 80;
      const to = { ArrowRight: video.currentTime + 5, ArrowUp: video.currentTime + 5, ArrowLeft: video.currentTime - 5, ArrowDown: video.currentTime - 5, Home: 0, End: total }[e.key];
      if (to === undefined) return;
      e.preventDefault();
      video.currentTime = Math.min(Math.max(to, 0), total);
      draw();
    });
  }

  // Layouts and themes: each chip shows the home page in its layout, in
  // the Mix theme, or in its theme, in the Blend layout; the other group
  // goes back to its default, which the picture shows.
  const gallery = $("[data-gallery]");
  if (gallery) {
    const show = crossfader($(".gallery-img", gallery));
    const name = $("[data-gallery-name]", gallery);
    const desc = $("[data-gallery-desc]", gallery);
    const chips = $$("[data-kind]", gallery);
    const src = (chip) => `${ROOT}assets/shots/${chip.dataset.kind}-${chip.dataset.id}.webp`;
    chips.forEach((chip) => {
      const pre = new Image();
      chip.addEventListener("pointerenter", () => (pre.src = src(chip)), { once: true });
      chip.addEventListener("click", () => {
        if (chip.classList.contains("is-current")) return;
        const layout = chip.dataset.kind === "layout";
        chips.forEach((c) => {
          const on = c === chip || (c.dataset.kind !== chip.dataset.kind && c.dataset.id === (layout ? "mix" : "blend"));
          c.classList.toggle("is-current", on);
          c.setAttribute("aria-pressed", String(on));
        });
        const named = { name: chip.textContent.trim() };
        show(src(chip), layout ? text("gallery_layout", "MixMusic's home page in the {name} layout and the Mix theme.", named) : text("gallery_theme", "MixMusic's home page in the {name} theme and the Blend layout.", named));
        name.textContent = layout ? text("gallery_name_layout", "{name}, in the Mix theme", named) : text("gallery_name_theme", "{name}, in the Blend layout", named);
        desc.textContent = chip.dataset.desc;
        const accent = $(".dots i:nth-child(2)", chip)?.style.background;
        gallery.style.setProperty("--glow", accent || "#cf6e74");
      });
    });
  }

  // The player in the hero: a working copy of MixMusic's window in its
  // default look, playing Creative Commons songs from this site, with its
  // mini player for the mini player button, and the same player on an
  // Android phone in front of it, which narrow screens show alone.
  const wrap = $("[data-demo-wrap]");
  if (wrap) {
    const SONGS = [
      { title: "Local Forecast - Elevator", file: "local-forecast-elevator", dur: 189, cover: 10, art: "#cf6e74" },
      { title: "Carefree", file: "carefree", dur: 205, cover: 14, art: "#51b4ec" },
      { title: "Wallpaper", file: "wallpaper", dur: 220, cover: 11, art: "#d864a4" },
      { title: "Inspired", file: "inspired", dur: 286, cover: 13, art: "#df6d5d" },
      { title: "Fluffing a Duck", file: "fluffing-a-duck", dur: 67, cover: 9, art: "#8cc0bd" },
      { title: "Monkeys Spinning Monkeys", file: "monkeys-spinning-monkeys", dur: 125, cover: 15, art: "#db9361" },
    ];
    // The speed button's steps, as the app's menu has them.
    const SPEEDS = [1, 1.25, 1.5, 2, 0.75];
    const ARTIST = "Kevin MacLeod";
    const audio = $("[data-audio]", wrap);
    const all = (sel) => $$(sel, wrap);
    const clock = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;
    const st = { order: SONGS.map((_, i) => i), ordered: null, pos: 0, repeat: "off", liked: new Set(), disliked: new Set(), panel: "queue", query: "", speed: 0 };
    const song = () => SONGS[st.order[st.pos]];
    const duration = () => (Number.isFinite(audio.duration) && audio.duration > 0 ? audio.duration : song().dur);
    const speedLabel = (x) => `${x}×`;
    let loaded = -1;

    function drawTime() {
      const total = duration();
      const ratio = Math.min(audio.currentTime / total, 1) || 0;
      all("[data-fill]").forEach((f) => (f.style.width = `${ratio * 100}%`));
      all("[data-fill-line]").forEach((f) => (f.style.width = `${ratio * 100}%`));
      all("[data-elapsed]").forEach((e) => (e.textContent = clock(audio.currentTime)));
      all("[data-total]").forEach((e) => (e.textContent = clock(total)));
      all("[data-seek]").forEach((s) => {
        s.setAttribute("aria-valuenow", String(Math.round(ratio * 100)));
        s.setAttribute("aria-valuetext", `${clock(audio.currentTime)} of ${clock(total)}`);
      });
    }

    function drawSong() {
      const t = song();
      const cover = `${ROOT}assets/covers/cover-${t.cover}.webp`;
      all("[data-cover]").forEach((img) => (img.src = cover));
      all("[data-cover-alt]").forEach((img) => (img.alt = `A cover made for ${t.title} on this page`));
      all("[data-title]").forEach((e) => (e.textContent = t.title));
      all("[data-artist]").forEach((e) => (e.textContent = ARTIST));
      all("[data-like]").forEach((b) => b.setAttribute("aria-pressed", String(st.liked.has(t.file))));
      all("[data-dislike]").forEach((b) => b.setAttribute("aria-pressed", String(st.disliked.has(t.file))));
      all("[data-liked-count]").forEach((e) => (e.textContent = String(st.liked.size)));
      wrap.style.setProperty("--art", t.art);
      drawTime();
    }

    function drawPlay() {
      const playing = !audio.paused;
      all("[data-play]").forEach((b) => {
        b.classList.toggle("is-playing", playing);
        b.setAttribute("aria-label", playing ? "Pause" : "Play");
      });
    }

    function drawSpeed() {
      const x = SPEEDS[st.speed];
      audio.playbackRate = x;
      all("[data-speed-label]").forEach((e) => (e.textContent = x === 1 ? "" : speedLabel(x)));
      all("[data-speed-note]").forEach((e) => (e.textContent = x === 1 ? "" : ` · ${speedLabel(x)}`));
      all("[data-speed]").forEach((b) => b.setAttribute("aria-label", `Speed: ${speedLabel(x)}. Each click goes to the next step.`));
    }

    function row(i, current, onPick) {
      const t = SONGS[i];
      const li = document.createElement("li");
      const skipped = st.disliked.has(t.file);
      if (current) li.classList.add("is-current");
      if (skipped && !current) li.classList.add("is-skipped");
      const b = document.createElement("button");
      b.type = "button";
      b.innerHTML = `<img alt="" width="40" height="40" /><span class="r-text"><b></b><small></small></span><span class="r-time"></span>`;
      $("img", b).src = `${ROOT}assets/covers/cover-${t.cover}.webp`;
      $("b", b).textContent = t.title;
      $("small", b).textContent = ARTIST;
      $(".r-time", b).textContent = clock(t.dur);
      b.setAttribute("aria-label", `${current ? "Playing: " : "Play "}${t.title} by ${ARTIST}${skipped && !current ? ", disliked: the queue passes over it" : ""}`);
      if (current) b.setAttribute("aria-current", "true");
      b.addEventListener("click", () => {
        const list = li.parentElement;
        onPick();
        $("[aria-current]", list)?.focus();
      });
      li.append(b);
      return li;
    }

    function drawLists() {
      drawPhone();
      all("[data-queue]").forEach((list) => {
        list.replaceChildren();
        st.order.forEach((i, at) => {
          if (at < st.pos) return;
          list.append(row(i, at === st.pos, () => play(at)));
        });
      });
      const q = st.query.trim().toLowerCase();
      $("[data-page='now']", wrap).hidden = !!q;
      $("[data-page='search']", wrap).hidden = !q;
      $("[data-rail-search]", wrap).classList.toggle("is-on", !!q);
      if (!q) return;
      $("[data-query]", wrap).textContent = st.query.trim();
      const results = $("[data-results]", wrap);
      results.replaceChildren();
      const found = SONGS.map((t, i) => [t, i]).filter(([t]) => `${t.title} ${ARTIST}`.toLowerCase().includes(q));
      if (!found.length) {
        const li = document.createElement("li");
        li.className = "app-empty";
        li.textContent = `Nothing here matches “${st.query.trim()}”. These six songs are all by Kevin MacLeod.`;
        results.append(li);
        return;
      }
      for (const [, i] of found) {
        results.append(row(i, i === st.order[st.pos], () => play(st.order.indexOf(i))));
      }
    }

    function load() {
      if (loaded === st.order[st.pos]) return;
      loaded = st.order[st.pos];
      audio.src = `${ROOT}assets/music/${song().file}.m4a`;
      audio.playbackRate = SPEEDS[st.speed];
    }
    // A song picked by hand plays, disliked or not.
    function play(at) {
      if (at !== undefined) {
        st.pos = at;
        audio.pause();
        audio.currentTime = 0;
      }
      load();
      listen();
      audio.play().catch(() => {});
      drawSong();
      drawLists();
    }
    function toggle() {
      if (audio.paused) play();
      else audio.pause();
    }
    // The queue passes over the songs you dislike, forward and back.
    const liked = (at) => !st.disliked.has(SONGS[st.order[at]].file);
    function step(from, dir) {
      for (let at = from + dir; at >= 0 && at < st.order.length; at += dir) if (liked(at)) return at;
      return -1;
    }
    function next(auto) {
      if (auto && st.repeat === "one") return play(st.pos);
      let at = step(st.pos, 1);
      if (at < 0 && (st.repeat === "all" || !auto)) at = step(-1, 1);
      if (at >= 0) return play(at);
      audio.pause();
    }
    function prev() {
      const at = step(st.pos, -1);
      if (audio.currentTime > 3 || at < 0) {
        audio.currentTime = 0;
        return drawTime();
      }
      play(at);
    }

    all("[data-play]").forEach((b) => b.addEventListener("click", toggle));
    all("[data-next]").forEach((b) => b.addEventListener("click", () => next(false)));
    all("[data-prev]").forEach((b) => b.addEventListener("click", prev));
    // A song is liked or disliked, not both; disliking the song that plays
    // moves on from it at once.
    all("[data-like]").forEach((b) =>
      b.addEventListener("click", () => {
        const f = song().file;
        if (st.liked.has(f)) st.liked.delete(f);
        else {
          st.liked.add(f);
          st.disliked.delete(f);
        }
        drawSong();
        drawLists();
      }),
    );
    all("[data-dislike]").forEach((b) =>
      b.addEventListener("click", () => {
        const f = song().file;
        const on = !st.disliked.has(f);
        if (on) {
          st.disliked.add(f);
          st.liked.delete(f);
        } else st.disliked.delete(f);
        drawSong();
        drawLists();
        if (on && !audio.paused) next(false);
      }),
    );
    // Repeat and shuffle: the laptop's bar and the phone's sheet each have
    // one, which show the same.
    all("[data-repeat]").forEach((b) =>
      b.addEventListener("click", () => {
        st.repeat = { off: "all", all: "one", one: "off" }[st.repeat];
        all("[data-repeat]").forEach((r) => {
          r.dataset.mode = st.repeat;
          r.setAttribute("aria-pressed", String(st.repeat !== "off"));
          r.setAttribute("aria-label", `Repeat: ${st.repeat}`);
        });
        drawSong();
      }),
    );
    all("[data-shuffle]").forEach((b) => b.addEventListener("click", () => {
      const head = st.order.slice(0, st.pos + 1);
      if (!st.ordered) {
        // Shuffle what is still to come; turning it off puts it back.
        st.ordered = st.order.slice(st.pos + 1);
        const rest = st.ordered.slice();
        for (let k = rest.length - 1; k > 0; k--) {
          const j = Math.floor(Math.random() * (k + 1));
          [rest[k], rest[j]] = [rest[j], rest[k]];
        }
        st.order = head.concat(rest);
      } else {
        st.order = head.concat(st.ordered);
        st.ordered = null;
      }
      all("[data-shuffle]").forEach((x) => x.setAttribute("aria-pressed", String(!!st.ordered)));
      drawSong();
      drawLists();
    }));
    // The speed: each click the next step, at the song's own pitch.
    all("[data-speed]").forEach((b) =>
      b.addEventListener("click", () => {
        st.speed = (st.speed + 1) % SPEEDS.length;
        drawSpeed();
      }),
    );

    // Seeking and the volume: a click or a drag on the slider, or the arrows.
    function slider(el, set, nudge) {
      const at = (x) => {
        const r = el.getBoundingClientRect();
        return Math.min(Math.max((x - r.left) / r.width, 0), 1);
      };
      el.addEventListener("pointerdown", (e) => {
        el.setPointerCapture(e.pointerId);
        set(at(e.clientX));
        const move = (ev) => set(at(ev.clientX));
        el.addEventListener("pointermove", move);
        el.addEventListener("pointerup", () => el.removeEventListener("pointermove", move), { once: true });
      });
      el.addEventListener("keydown", (e) => {
        const d = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1 }[e.key];
        if (!d) return;
        e.preventDefault();
        nudge(d);
      });
    }
    all("[data-seek]").forEach((el) =>
      slider(el, (r) => {
        load();
        audio.currentTime = r * duration();
        drawTime();
      }, (d) => {
        audio.currentTime = Math.min(Math.max(audio.currentTime + d * 5, 0), duration());
        drawTime();
      }),
    );
    const vol = $("[data-volume]", wrap);
    const mute = $("[data-mute]", wrap);
    const setVolume = (v) => {
      audio.volume = v;
      audio.muted = false;
      drawVolume();
    };
    const drawVolume = () => {
      const v = audio.muted ? 0 : audio.volume;
      $(".a-fill", vol).style.width = `${v * 100}%`;
      vol.setAttribute("aria-valuenow", String(Math.round(v * 100)));
      mute.classList.toggle("is-muted", v === 0);
      mute.setAttribute("aria-label", audio.muted ? "Unmute" : "Mute");
    };
    audio.volume = 0.8;
    audio.preservesPitch = true;
    slider(vol, setVolume, (d) => setVolume(Math.min(Math.max(audio.volume + d * 0.05, 0), 1)));
    mute.addEventListener("click", () => {
      audio.muted = !audio.muted;
      drawVolume();
    });

    // The side panel shows up next or the lyrics; these songs have none.
    const showPanel = (p) => {
      st.panel = p;
      $("[data-panel-title]", wrap).textContent = p === "lyrics" ? "Lyrics" : "Up next";
      $("[data-panel-queue]", wrap).hidden = p !== "queue";
      $("[data-panel-lyrics]", wrap).hidden = p !== "lyrics";
      $("[data-panel-clear]", wrap).hidden = p !== "queue";
      all("[data-show]").forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.show === p)));
    };
    all("[data-show]").forEach((b) => b.addEventListener("click", () => showPanel(b.dataset.show)));

    // Search: typing turns the pane into the search page, as in the app.
    const search = $("[data-search]", wrap);
    search.addEventListener("input", () => {
      st.query = search.value;
      drawLists();
    });
    search.addEventListener("keydown", (e) => {
      if (e.key !== "Escape") return;
      search.value = st.query = "";
      drawLists();
    });
    $("[data-back]", wrap).addEventListener("click", () => {
      search.value = st.query = "";
      drawLists();
    });

    // The mini player, and back.
    all("[data-to-mini]").forEach((b) => b.addEventListener("click", () => setView("mini")));
    all("[data-to-full]").forEach((b) => b.addEventListener("click", () => setView("full")));
    function setView(v) {
      wrap.dataset.view = v;
      fit();
      if (!audio.paused) listen();
    }

    audio.addEventListener("timeupdate", drawTime);
    audio.addEventListener("loadedmetadata", drawTime);
    audio.addEventListener("play", drawPlay);
    audio.addEventListener("pause", drawPlay);
    audio.addEventListener("ended", () => next(true));

    // The visualizer: the spectrum of what plays over the foot of the
    // sleeve, 48 bars in the accent, as the app draws it.
    const canvas = $("[data-viz]", wrap);
    const ctx = canvas.getContext("2d");
    let analyser = null;
    let bins = null;
    function listen() {
      if (analyser || reduced.matches || !canvas.offsetParent) return;
      try {
        const ac = new (window.AudioContext || window.webkitAudioContext)();
        const source = ac.createMediaElementSource(audio);
        analyser = ac.createAnalyser();
        analyser.fftSize = 256;
        analyser.smoothingTimeConstant = 0.8;
        source.connect(analyser);
        analyser.connect(ac.destination);
        bins = new Uint8Array(analyser.frequencyBinCount);
        audio.addEventListener("play", () => ac.resume());
        requestAnimationFrame(frame);
      } catch {
        analyser = null;
      }
    }
    function frame() {
      requestAnimationFrame(frame);
      const w = canvas.width;
      const h = canvas.height;
      ctx.clearRect(0, 0, w, h);
      if (audio.paused) return;
      analyser.getByteFrequencyData(bins);
      const bars = 48;
      const bw = w / bars;
      ctx.fillStyle = getComputedStyle(wrap).getPropertyValue("--art").trim() || "#00bde3";
      ctx.globalAlpha = 0.85;
      for (let i = 0; i < bars; i++) {
        // The lower bins carry the music: spread them over the bars.
        const v = bins[Math.floor((i * bins.length) / (bars * 2))] / 255;
        if (!v) continue;
        const bh = Math.max(2, v * h);
        ctx.fillRect(i * bw + 1, h - bh, bw - 2, bh);
      }
    }

    // The phone: MixMusic's phone layout (phoneshell.go). Its tabs show
    // their pages afresh; Home's tiles and quick picks, the search and the
    // liked songs play what they show, as the laptop does; and its player
    // bar opens the now playing sheet (nowsheet.go), whose chips or a
    // sideways swipe choose its page, and which a swipe down, a tap above
    // it, Escape or its button close.
    const phone = $("[data-phone]", wrap);
    const pst = { query: "" };
    const playSong = (i) => play(st.order.indexOf(i));
    const tiles = $("[data-p-tiles]", phone);
    // Listen again: the first four, two by two.
    SONGS.slice(0, 4).forEach((t, i) => {
      const li = document.createElement("li");
      const b = document.createElement("button");
      b.type = "button";
      b.className = "p-tile";
      b.dataset.pTile = String(i);
      b.innerHTML = `<img alt="" width="148" height="148" /><b></b><small></small>`;
      $("img", b).src = `${ROOT}assets/covers/cover-${t.cover}.webp`;
      $("b", b).textContent = t.title;
      $("small", b).textContent = `Song · ${ARTIST}`;
      b.setAttribute("aria-label", `Play ${t.title} by ${ARTIST}`);
      b.addEventListener("click", () => playSong(i));
      li.append(b);
      tiles.append(li);
    });
    function rows(list, found) {
      list.replaceChildren(...found.map((i) => row(i, i === st.order[st.pos], () => playSong(i))));
    }
    function drawPhone() {
      const cur = st.order[st.pos];
      $$("[data-p-tile]", phone).forEach((b) => {
        const on = Number(b.dataset.pTile) === cur;
        b.classList.toggle("is-current", on);
        if (on) b.setAttribute("aria-current", "true");
        else b.removeAttribute("aria-current");
      });
      rows($("[data-p-picks]", phone), SONGS.map((_, i) => i));
      const q = pst.query.trim().toLowerCase();
      const found = SONGS.map((_, i) => i).filter((i) => `${SONGS[i].title} ${ARTIST}`.toLowerCase().includes(q));
      const results = $("[data-p-results]", phone);
      rows(results, found);
      if (!found.length) {
        const li = document.createElement("li");
        li.className = "app-empty p-empty";
        li.textContent = `Nothing here matches “${pst.query.trim()}”. These six songs are all by Kevin MacLeod.`;
        results.append(li);
      }
      const liked = SONGS.map((_, i) => i).filter((i) => st.liked.has(SONGS[i].file));
      rows($("[data-p-liked]", phone), liked);
      $("[data-p-liked-empty]", phone).hidden = liked.length > 0;
    }
    const pSearch = $("[data-p-search]", phone);
    pSearch.addEventListener("input", () => {
      pst.query = pSearch.value;
      drawPhone();
    });

    function showTab(tab) {
      $$("[data-p-page]", phone).forEach((pg) => {
        pg.hidden = pg.dataset.pPage !== tab;
        pg.scrollTop = 0;
      });
      $$("[data-p-tab]", phone).forEach((b) => b.setAttribute("aria-current", b.dataset.pTab === tab ? "page" : "false"));
    }
    $$("[data-p-tab]", phone).forEach((b) => b.addEventListener("click", () => showTab(b.dataset.pTab)));

    const sheet = $("[data-p-sheet]", phone);
    const pages = $("[data-p-sheet-pages]", phone);
    const sheetPages = $$("[data-p-sheet-page]", phone);
    const chips = $$("[data-p-chip]", phone);
    const opener = $("[data-p-open]", phone);
    let page = 0;
    function choose(n) {
      if (n < 0 || n >= sheetPages.length) return;
      const from = n > page ? 1 : -1;
      sheetPages.forEach((pg, i) => {
        pg.hidden = i !== n;
        pg.classList.toggle("is-in", i === n && n !== page);
        pg.style.setProperty("--from", String(from));
      });
      chips.forEach((c, i) => c.setAttribute("aria-pressed", String(i === n)));
      page = n;
    }
    function openSheet() {
      sheet.inert = false;
      phone.classList.add("is-sheet");
      choose(0);
      sheetPages[0].scrollTop = 0;
      $("[data-p-close]", phone).focus({ preventScroll: true });
    }
    function closeSheet() {
      phone.classList.remove("is-sheet");
      sheet.inert = true;
      opener.focus({ preventScroll: true });
    }
    opener.addEventListener("click", openSheet);
    $("[data-p-close]", phone).addEventListener("click", closeSheet);
    $("[data-p-scrim]", phone).addEventListener("click", closeSheet);
    phone.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && phone.classList.contains("is-sheet")) {
        e.stopPropagation();
        closeSheet();
      }
    });
    chips.forEach((c, i) => c.addEventListener("click", () => choose(i)));
    // A sideways swipe over the pages goes to the next or the one before.
    pages.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      const x0 = e.clientX;
      const y0 = e.clientY;
      const up = (ev) => {
        const dx = ev.clientX - x0;
        if (Math.abs(dx) > 48 && Math.abs(dx) > Math.abs(ev.clientY - y0)) choose(page + (dx < 0 ? 1 : -1));
      };
      pages.addEventListener("pointerup", up, { once: true });
      pages.addEventListener("pointercancel", () => pages.removeEventListener("pointerup", up), { once: true });
    });
    // A swipe down the sheet's head closes it, past a third of the way it
    // would have to go; a shorter one lets it back.
    const head = $("[data-p-sheet-head]", phone);
    head.addEventListener("pointerdown", (e) => {
      if (e.button !== 0 || e.target.closest("button")) return;
      const scale = phone.getBoundingClientRect().height / phone.offsetHeight || 1;
      const y0 = e.clientY;
      let dy = 0;
      head.setPointerCapture(e.pointerId);
      sheet.classList.add("is-dragged");
      const move = (ev) => {
        dy = Math.max(0, (ev.clientY - y0) / scale);
        sheet.style.transform = `translateY(${dy}px)`;
      };
      const end = () => {
        head.removeEventListener("pointermove", move);
        sheet.classList.remove("is-dragged");
        sheet.style.transform = "";
        if (dy > sheet.offsetHeight / 3) closeSheet();
      };
      head.addEventListener("pointermove", move);
      head.addEventListener("pointerup", end, { once: true });
      head.addEventListener("pointercancel", end, { once: true });
    });

    // The status bar's clock: the visitor's own time.
    const clockEl = $("[data-p-clock]", phone);
    const tick = () => {
      const d = new Date();
      clockEl.textContent = `${d.getHours()}:${String(d.getMinutes()).padStart(2, "0")}`;
    };
    tick();
    setInterval(tick, 30000);

    // The window is drawn at the app's 1280x820 and scaled to its frame,
    // the laptop's screen; it lies down flat as it scrolls up to the
    // middle. The phone is drawn at 384x804 and scaled to 22% of the
    // column in front of the laptop, from 980 wide, or to the column where
    // it stands alone, up to 700 wide (phone.css).
    const frameEl = $("[data-app-frame]", wrap);
    const mini = $("[data-mini]", wrap);
    function fit() {
      const w = wrap.clientWidth;
      const narrow = w <= 700;
      frameEl.style.setProperty("--fit", (frameEl.clientWidth / 1280).toFixed(4));
      mini.style.setProperty("--mfit", Math.min(1.5, w / 440).toFixed(4));
      phone.style.setProperty("--pfit", (narrow ? Math.min(0.92, (w - 8) / 384) : (w * 0.22) / 384).toFixed(4));
    }
    addEventListener("resize", fit);
    fit();
    if (!reduced.matches) {
      const app = $("[data-app]", wrap);
      let ticking = false;
      const tilt = () => {
        ticking = false;
        const top = wrap.getBoundingClientRect().top;
        const t = Math.min(Math.max((top - innerHeight * 0.12) / (innerHeight * 0.6), 0), 1);
        app.style.setProperty("--tilt", `${(t * 10).toFixed(2)}deg`);
        app.style.setProperty("--tilt-scale", (1 - t * 0.03).toFixed(4));
      };
      addEventListener("scroll", () => {
        if (!ticking) {
          ticking = true;
          requestAnimationFrame(tilt);
        }
      }, { passive: true });
      tilt();
    }

    drawSong();
    drawPlay();
    drawSpeed();
    drawLists();
    drawVolume();
  }

  // Two services, one queue: the columns of each service slide together
  // into one queue as the section scrolls by. Every row fits in the window
  // under the bar: in a lower window the rows are lower, their covers
  // smaller, and a row too low for the artist's line keeps the title.
  // Where even that wouldn't fit, as on a phone turned sideways, the
  // section shows its queue as it is without script, until the window
  // grows again.
  const merge = $("[data-merge]");
  if (merge && !reduced.matches) {
    const stage = $("[data-merge-stage]", merge);
    const rows = $$(".merge-row", merge);
    const labels = {
      spotify: $(".merge-label-spotify", merge),
      youtube: $(".merge-label-youtube", merge),
      queue: $(".merge-label-queue", merge),
    };
    const ease = (x) => 1 - Math.pow(1 - x, 3);
    const clamp = (x) => Math.min(Math.max(x, 0), 1);
    const top = 40;
    // The lowest row: a title's line and the row's padding.
    const lowest = 30;
    // live says whether the rows fit, the section laid out to move them.
    const live = () => {
      merge.classList.add("is-live");
      if ((stage.clientHeight - top) / rows.length - 8 >= lowest) return true;
      merge.classList.remove("is-live");
      for (const el of [...rows, ...Object.values(labels)]) {
        for (const p of ["width", "height", "transform", "opacity"]) el.style.removeProperty(p);
      }
      return false;
    };
    let moving = live();
    let ticking = false;
    const place = () => {
      ticking = false;
      if (!moving) return;
      const w = stage.clientWidth;
      const h = stage.clientHeight;
      const step = Math.min(64, (h - top) / rows.length);
      const rowH = step - 8;
      // The cover fills the row inside its padding, 44 px at most.
      stage.style.setProperty("--cover", `${Math.min(44, rowH - 12)}px`);
      stage.classList.toggle("is-low", rowH < 44);
      const endW = Math.min(440, w);
      const xEnd = 0;
      const gap = Math.min(96, w * 0.08);
      // Phones have no room for two columns: the services start as two
      // lanes, one kept left and one kept right.
      const stacked = (w - gap) / 2 < 220;
      const colW = stacked ? endW * 0.84 : Math.min(380, (w - gap) / 2);
      const x0 = 0;
      const x1 = stacked ? endW - colW : colW + gap;
      const startTop = top;
      const r = merge.getBoundingClientRect();
      const span = merge.offsetHeight - (innerHeight - 64);
      const q = clamp((-r.top / Math.max(span, 1) - 0.12) / 0.7);
      const seen = { spotify: 0, youtube: 0 };
      rows.forEach((row, k) => {
        const src = row.dataset.src;
        const i = seen[src]++;
        const sx = src === "spotify" ? x0 : x1;
        const ey = top + k * step;
        // On phones each row keeps its place in the queue and only moves
        // sideways, out of its service's lane, so no two rows ever cross.
        const sy = stacked ? ey : startTop + i * step;
        const e = ease(clamp(q * 1.35 - k * 0.05));
        const x = sx + (xEnd - sx) * e;
        const y = sy + (ey - sy) * e;
        row.style.width = `${colW + (endW - colW) * e}px`;
        row.style.height = `${rowH}px`;
        row.style.transform = `translate(${x}px, ${y}px)`;
        row.classList.toggle("is-merged", e > 0.98);
      });
      labels.spotify.style.transform = `translate(${x0}px, ${startTop - 34}px)`;
      const yw = labels.youtube.offsetWidth;
      labels.youtube.style.transform = stacked
        ? `translate(${endW - yw}px, ${startTop - 34}px)`
        : `translate(${x1}px, ${startTop - 34}px)`;
      labels.queue.style.transform = `translate(${xEnd}px, 4px)`;
      labels.spotify.style.opacity = labels.youtube.style.opacity = String(clamp(1 - q * 2.5));
      labels.queue.style.opacity = String(clamp(q * 2.5 - 1.5));
    };
    const ask = () => {
      if (!ticking) {
        ticking = true;
        requestAnimationFrame(place);
      }
    };
    addEventListener("scroll", ask, { passive: true });
    addEventListener("resize", () => {
      moving = live();
      ask();
    });
    place();
  }

  // The visitor's system names the download buttons and marks its card. An
  // iPad names itself a Mac, which has no touch screen.
  const os = /iPhone|iPad/.test(ua) || (mac && navigator.maxTouchPoints > 1)
    ? "ios"
    : mac
      ? "mac"
      : /Win/.test(platform)
        ? "windows"
        : /Android/.test(ua)
          ? "android"
          : /Linux|X11/.test(platform)
            ? "linux"
            : "other";
  // An iPhone or iPad installs its download with a tool of its own, which
  // its card tells: only the card is marked.
  const names = { mac: "macOS", windows: "Windows", linux: "Linux", android: "Android" };
  // Words that change in place morph into the new ones where morph.js
  // runs; without it, they are simply set.
  const say = (el, words) => (window.MixMorph ? window.MixMorph.say(el, words) : (el.textContent = words));
  if (names[os]) {
    $$("[data-download-label]").forEach((label) => say(label, text("download_for", "Download for {os}", { os: names[os] })));
  }
  $(`.system[data-os="${os}"]`)?.classList.add("is-yours");
  // The buttons at the top and the end take the file of that card's button on
  // a Mac, on Windows and on an Android phone. Elsewhere they lead to the
  // cards: Linux's file depends on the distribution, an Android tablet may
  // be a TV, which has an APK of its own, and an iPhone or iPad has no
  // button that takes a file.
  const oneFile = os === "mac" || os === "windows" || (os === "android" && /Mobile/.test(ua));
  const takeFile = () => {
    if (!oneFile) return;
    const file = $(`.system[data-os="${os}"] .btn[data-file]`);
    $$("[data-download]").forEach((button) => (button.href = file.href));
  };
  takeFile();
  if (mac) {
    $$("kbd[data-mod]").forEach((k) => (k.textContent = "⌘"));
    $$("[data-mod-hint]").forEach((k) => (k.textContent = "⌘K"));
  }

  // The latest release's version and files, when they aren't the page's. A
  // file that release lacks, as the APKs may be, stays the page's.
  const built = $("[data-version]")?.textContent.trim();
  fetch(`https://api.github.com/repos/${REPO}/releases/latest`, { headers: { Accept: "application/vnd.github+json" } })
    .then((res) => (res.ok ? res.json() : null))
    .then((rel) => {
      const version = String(rel?.tag_name || "").replace(/^v/, "");
      if (!version || version === built) return;
      $$("[data-version]").forEach((v) => say(v, version));
      const files = new Map((Array.isArray(rel.assets) ? rel.assets : []).map((a) => [a.name, String(a.browser_download_url)]));
      $$("a[data-file]").forEach((link) => {
        const file = files.get(link.href.split("/").pop().replace(built, version));
        if (file?.startsWith(`https://github.com/${REPO}/releases/download/`)) link.href = file;
      });
      takeFile();
    })
    .catch(() => {});
})();
