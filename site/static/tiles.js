// Feature cards that act out what they do (#358): the tiles of "What's new" and
// of the features, and the plugin card of "Make it yours", beside the theme's
// demo (demos.js).
// For each card below, this draws a
// picture of a small, simplified piece of the app, in place of the still
// one the page has without script, and a list of timed steps. The pictures
// play on their own, again and again, while their card is well in the
// window: the steps, a moment on how they end, back to how they start, and
// a moment there. Cards that come into the window together start a little
// apart, so that they don't move at once. A card out of the window goes
// back to its start, to play from there once back. A card holds where it is
// while it's hovered or has the keyboard's focus, which is how to stop one,
// and goes on once the pointer or the focus leaves. The songs, devices,
// channels and lyric lines are made up. tiles.css has the look.
//
// Under reduced motion nothing plays: each picture shows how it ends, and
// hovering or focusing a card changes nothing. Without script the page is
// as it was.
//
// An act is { card, art }. `card` is the heading the card has, and `art`
// draws its picture and returns { steps, rest, again, end }: `steps` is a
// list of [wait, change] pairs, each change made `wait` milliseconds after
// the one before it; `rest` puts the picture as it starts, at once;
// `again`, if there, are the steps that take it back there as it plays
// again, else `rest` alone; and `end`, if there, draws how it ends, else
// `rest` and every step at once do.
(() => {
  const reduced = () => (window.MixReveal ? window.MixReveal.reduced : matchMedia("(prefers-reduced-motion: reduce)").matches);
  const q = (el, s) => el.querySelector(s);
  const qa = (el, s) => [...el.querySelectorAll(s)];
  const make = (html) => {
    const t = document.createElement("template");
    t.innerHTML = html.trim();
    return t.content.firstElementChild;
  };
  // The marker data-motion is that of the check of reduced motion
  // (motion.css, #360): what moves carries it. The pictures are of the
  // app, in English, so they read left to right on every page.
  const art = (kind, inner) => `<div class="tile-art tile-act ta-${kind}" aria-hidden="true" dir="ltr" data-motion>${inner}</div>`;
  // put puts a picture in a card: in place of its still one, or before
  // `before`, else first.
  const put = (card, html, before) => {
    const el = make(html);
    const still = card.querySelector(":scope > .tile-art");
    if (still) still.replaceWith(el);
    else card.insertBefore(el, before || card.firstElementChild);
    return el;
  };
  // snap makes change at once, without the transitions of el and what it
  // holds.
  const snap = (el, change) => {
    el.classList.add("is-snap");
    change();
    void el.offsetWidth;
    el.classList.remove("is-snap");
  };
  // pop plays el's pop again.
  const pop = (el) => {
    el.classList.remove("is-pop");
    void el.offsetWidth;
    el.classList.add("is-pop");
  };
  // each is n steps, wait apart, the i-th of which calls change(i).
  const each = (n, wait, change) => Array.from({ length: n }, (_, i) => [wait, () => change(i + 1)]);
  const use = (id, size = 12) => `<svg class="icon" width="${size}" height="${size}"><use href="#${id}" /></svg>`;
  const check = '<span class="ta-check"><svg viewBox="0 0 12 12"><path d="M2.5 6.2 5 8.5l4.5-5" /></svg></span>';
  const clock = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
  // seg is a segmented control of labels, whose mark segTo slides to the
  // i-th.
  const seg = (labels) => `<div class="ta-seg" style="--n: ${labels.length}"><span class="ta-seg-mark"></span>${labels.map((l) => `<span>${l}</span>`).join("")}</div>`;
  const segTo = (el, i) => {
    el.style.setProperty("--at", i);
    qa(el, "span:not(.ta-seg-mark)").forEach((s, j) => s.classList.toggle("is-on", j === i));
  };

  const acts = [];

  // The song in another quality, as the badge beside it tells: what it
  // streams, and what an hour of it takes.
  acts.push({
    card: "Audio quality",
    art: (card) => {
      const levels = [["Data saver", 50, 22], ["Normal", 130, 58], ["High", 256, 115]];
      const el = put(card, art("quality", `
        <div class="ta-row"><span class="ta-cover"></span><span class="ta-text"><strong>Neon Tide</strong><small>Kaori Ume</small></span><span class="ta-pill is-accent" data-badge></span></div>
        ${seg(levels.map(([name]) => name))}
        <div class="ta-bar"><i></i></div>
        <p class="ta-hour"><small>An hour of music</small><strong data-hour></strong></p>`));
      const control = q(el, ".ta-seg");
      const badge = q(el, "[data-badge]");
      const hour = q(el, "[data-hour]");
      const bar = q(el, ".ta-bar");
      const show = (i) => {
        const [, rate, size] = levels[i];
        segTo(control, i);
        badge.textContent = `Opus ${rate} kbit/s`;
        hour.textContent = `${size} MB`;
        bar.style.setProperty("--ta-fill", size / 115);
      };
      const to = (i) => () => {
        show(i);
        pop(badge);
      };
      return {
        rest: () => snap(el, () => {
          show(1);
          badge.classList.remove("is-pop");
        }),
        steps: [[1300, to(2)], [1900, to(0)]],
        again: [[0, to(1)]],
      };
    },
  });

  // Panes of glass over a cover's colours, which go over to the next
  // song's.
  acts.push({
    card: "The Glass layout",
    art: (card) => {
      const songs = [["Neon Tide", "#52e4ea", "#5181ec"], ["Slow Static", "#7769d3", "#cf6e74"], ["Paper Planets", "#e99453", "#d96472"]];
      const el = put(card, art("glass", `
        ${songs.map(([, a, b]) => `<span class="ta-wash" style="--a: ${a}; --b: ${b}"></span>`).join("")}
        <div class="ta-panes"><i></i><i></i><i></i><i></i></div>
        <p class="ta-dock"><span class="ta-cover"></span><strong data-song></strong>${use("i-pause", 14)}</p>`));
      const washes = qa(el, ".ta-wash");
      const cover = q(el, ".ta-dock .ta-cover");
      const name = q(el, "[data-song]");
      const play = (i) => () => {
        washes.forEach((w, j) => w.classList.toggle("is-shown", j === i));
        name.textContent = songs[i][0];
        cover.style.setProperty("--tint", songs[i][1]);
      };
      return {
        rest: () => snap(el, play(0)),
        steps: [[1700, play(1)], [2300, play(2)]],
        again: [[0, play(0)]],
      };
    },
  });

  // Track info, line by line: who made the song, then a concert to come.
  acts.push({
    card: "Song credits",
    art: (card) => {
      const lines = [["Written by", "Kaori Ume"], ["Produced by", "Mira Vale"], ["Label", "Paper Boat"], ["Released", "14 March 2025"]];
      const el = put(card, art("credits", `
        <p class="ta-head">Neon Tide</p>
        <dl>${lines.map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join("")}</dl>
        <p class="ta-gig"><span class="ta-text"><strong>Harbor Hall</strong><small>12 June, Kaori Ume</small></span><span class="ta-pill is-accent">Tickets</span></p>`));
      const rows = [...qa(el, "dl div"), q(el, ".ta-gig")];
      const show = (n) => rows.forEach((r, i) => r.classList.toggle("is-in", i < n));
      return {
        rest: () => snap(el, () => show(0)),
        steps: [[500, () => show(1)], ...each(rows.length - 1, 260, (i) => show(i + 1))],
      };
    },
  });

  // The focus going down a list by the arrows, and what a screen reader
  // reads of each song.
  acts.push({
    card: "By ear and by keyboard",
    art: (card) => {
      const songs = [["Neon Tide", "Kaori Ume", "#52e4ea"], ["Slow Static", "Mira Vale", "#7769d3"], ["Paper Planets", "Velvet Ferries", "#ec8051"]];
      const says = (i, more = "") => `${songs[i][0]}, ${songs[i][1]}, button${more}, ${i + 1} of ${songs.length}`;
      // The longest line stands unseen under the others, so that the card
      // is as high in each step where it wraps.
      const el = put(card, art("ear", `
        <div class="ta-songs"><span class="ta-focus"></span>${songs.map(([n, a, c]) => `<div class="ta-row"><span class="ta-cover" style="--tint: ${c}"></span><span class="ta-text"><strong>${n}</strong><small>${a}</small></span></div>`).join("")}</div>
        <p class="ta-heard"><span class="ta-pill is-accent" data-key></span><span class="ta-says"><span class="ta-room">${says(2, ", playing")}</span><span data-heard></span></span></p>`));
      const ring = q(el, ".ta-focus");
      const key = q(el, "[data-key]");
      const heard = q(el, "[data-heard]");
      const to = (i, pressed, more) => () => {
        ring.style.setProperty("--at", i);
        key.textContent = pressed;
        heard.textContent = says(i, more);
      };
      return {
        rest: () => snap(el, to(0, "Tab")),
        steps: [[1500, to(1, "↓")], [1500, to(2, "↓")], [1500, to(2, "Enter", ", playing")]],
        again: [[0, to(0, "Home")]],
      };
    },
  });

  // A dial tuned from station to station, and the song each has on air.
  const glided = (el, name, to, ms) => {
    el.style.setProperty("--glide", `${ms}ms`);
    el.style.setProperty(name, to);
  };
  acts.push({
    card: "Internet radio",
    art: (card) => {
      const stations = [
        ["Harbor Waves", "On air: Neon Tide", 0.17, "#52e4ea"],
        ["Night Owl Jazz", "On air: Slow Static", 0.5, "#7769d3"],
        ["Radio Meadow", "On air: Paper Planets", 0.83, "#ec8051"],
      ];
      const el = put(card, art("radio", `
        <div class="ta-row"><span class="ta-cover"></span><span class="ta-text ta-flip"><strong></strong><small></small></span><span class="ta-badge"><i></i>LIVE</span></div>
        <div class="ta-dial"><div class="ta-marks"></div><span class="ta-ph"></span></div>
        <div class="ta-names">${stations.map(([n]) => `<small>${n}</small>`).join("")}</div>`));
      const cover = q(el, ".ta-cover");
      const flip = q(el, ".ta-flip");
      const [name, song] = flip.children;
      const needle = q(el, ".ta-ph");
      const names = qa(el, ".ta-names small");
      const glide = 700;
      const at = (i, ms) => {
        glided(needle, "--at", stations[i][2], ms);
        names.forEach((n, j) => n.classList.toggle("is-on", j === i));
      };
      const say = (i) => {
        [name.textContent, song.textContent] = stations[i];
        cover.style.setProperty("--tint", stations[i][3]);
      };
      // The needle glides to the i-th station, whose name and song come in
      // as it gets there. Those before stay until then, so that a card held
      // meanwhile still names a station.
      const tune = (wait, i) => [
        [wait, () => at(i, glide)],
        [glide - 200, () => flip.classList.add("is-leaving")],
        [200, () => snap(flip, () => {
          flip.classList.replace("is-leaving", "is-coming");
          say(i);
        })],
        [30, () => flip.classList.remove("is-coming")],
      ];
      return {
        rest: () => snap(el, () => {
          flip.classList.remove("is-leaving", "is-coming");
          at(0, 0);
          say(0);
        }),
        steps: [...tune(1100, 1), ...tune(1700, 2)],
        again: tune(0, 0),
      };
    },
  });

  // Exclusive mode turned on: what the DAC gets goes from a converted copy
  // to the track as it is.
  const toggle = '<span class="ta-switch"><i></i></span>';
  acts.push({
    card: "Exclusive mode",
    art: (card) => {
      const el = put(card, art("excl", `
        <p class="ta-head">${use("i-headphones", 13)}Exclusive mode${toggle}</p>
        <dl class="ta-path">
          <div><dt>The track</dt><dd>24-bit · 96 kHz</dd></div>
          <div class="ta-got"><dt>Your DAC gets</dt><dd></dd></div>
        </dl>
        <span class="ta-saved">${check}<span></span></span>`));
      const got = q(el, ".ta-got dd");
      const state = q(el, ".ta-saved");
      const said = q(state, "span:last-child");
      const to = (on) => () => {
        el.classList.toggle("is-on", on);
        got.textContent = on ? "24-bit · 96 kHz" : "16-bit · 48 kHz";
      };
      const tell = (on) => () => {
        state.classList.toggle("is-done", on);
        said.textContent = on ? "Bit-perfect" : "Mixed and converted";
      };
      return {
        rest: () => snap(el, () => {
          to(false)();
          tell(false)();
          got.classList.remove("is-pop");
        }),
        steps: [[1100, () => el.classList.add("is-on")], [380, () => {
          to(true)();
          pop(got);
        }], [420, tell(true)]],
      };
    },
  });

  // The albums of a server at home come in, and a like reaches it.
  acts.push({
    card: "Your music server",
    art: (card) => {
      const albums = [["Tide Tables", "Kaori Ume", "#52e4ea"], ["Static Garden", "Mira Vale", "#7769d3"], ["Postcards", "Velvet Ferries", "#ec8051"]];
      const heart = '<svg class="ta-like" viewBox="0 0 24 24"><path d="M12 20.5S3.5 15.2 3.5 9.2A4.7 4.7 0 0 1 12 6.6a4.7 4.7 0 0 1 8.5 2.6c0 6-8.5 11.3-8.5 11.3Z" /></svg>';
      const el = put(card, art("server", `
        <p class="ta-head">${use("i-server", 13)}<span data-state></span></p>
        <ul class="ta-lib">${albums.map(([t, a, c]) => `<li><span class="ta-cover" style="--tint: ${c}"></span><span class="ta-text"><strong>${t}</strong><small>${a}</small></span>${heart}</li>`).join("")}</ul>`));
      const state = q(el, "[data-state]");
      const list = q(el, ".ta-lib");
      const liked = q(el, ".ta-like");
      const say = (text) => () => (state.textContent = text);
      const like = (on) => () => liked.classList.toggle("is-on", on);
      return {
        rest: () => snap(el, () => {
          list.classList.remove("is-in");
          like(false)();
          say("Signing in to your server")();
        }),
        steps: [[700, () => {
          say("Your server · 412 albums")();
          list.classList.add("is-in");
        }], [1500, like(true)], [500, say("Starred on your server too")]],
        // The albums stay as it plays again: they come in as the card does.
        again: [[0, () => {
          like(false)();
          say("Your server · 412 albums")();
        }]],
      };
    },
  });

  // Two songs, the second coming in on the beat as the first ends, with the
  // beats left counted down.
  acts.push({
    card: "Automix",
    art: (card) => {
      const wave = (n, seed) => Array.from({ length: n }, (_, i) => `<s style="--lv: ${(i % 4 === 0 ? 0.95 : 0.3 + ((i * seed) % 50) / 100).toFixed(2)}"></s>`).join("");
      const el = put(card, art("automix", `
        <div class="ta-row"><span class="ta-text"><strong></strong><small></small></span><span class="ta-chip"></span></div>
        <div class="ta-lanes"><div class="ta-lane">${wave(28, 37)}</div><div class="ta-lane">${wave(28, 23)}</div><span class="ta-ph"></span></div>`));
      const [title, sub] = q(el, ".ta-text").children;
      const chip = q(el, ".ta-chip");
      const [one, two] = qa(el, ".ta-lane");
      const head = q(el, ".ta-ph");
      const beat = 460;
      const say = (t, s, c) => {
        title.textContent = t;
        sub.textContent = s;
        chip.textContent = c;
      };
      const left = (n) => () => {
        say("Neon Tide", "Next: Slow Static", n === 1 ? "1 beat" : `${n} beats`);
        pop(chip);
      };
      return {
        rest: () => snap(el, () => {
          glided(head, "--at", 0.12, 0);
          one.style.setProperty("--on", 1);
          two.style.setProperty("--on", 0.35);
          chip.classList.remove("is-pop");
          say("Neon Tide", "Next: Slow Static", "4 beats");
        }),
        steps: [
          [500, () => glided(head, "--at", 0.38, 4 * beat)],
          [beat, left(3)], [beat, left(2)], [beat, left(1)],
          [beat, () => {
            say("Neon Tide + Slow Static", "The bass changes hands on the beat", "Blending");
            glided(head, "--at", 0.62, 4 * beat);
            two.style.setProperty("--on", 1);
          }],
          [2 * beat, () => one.style.setProperty("--on", 0.35)],
          [2 * beat, () => {
            say("Slow Static", "Mira Vale", "On the beat");
            glided(head, "--at", 0.9, 4 * beat);
          }],
          [4 * beat, () => {}],
        ],
      };
    },
  });

  // Lyrics over another app's window: a line lit word by word, the next one
  // taking its place, and the strip locked, for clicks to go through it.
  acts.push({
    card: "Floating lyrics",
    art: (card) => {
      const lines = [["Paper", "boats", "on", "a", "silver", "sea"], ["Drifting", "out", "to", "where", "you", "are"], ["Leave", "a", "light", "on", "in", "the", "bay"]];
      const el = put(card, art("float", `
        <div class="ta-app"><span><i></i><i></i><i></i></span><p></p><p></p><p></p><p></p></div>
        <div class="ta-strip"><p class="ly-now"></p><p class="ly-next"></p><span class="ta-pill">${use("i-lock", 11)}Clicks go through</span></div>`));
      const strip = q(el, ".ta-strip");
      const [now, next, lock] = strip.children;
      const show = (i) => {
        now.innerHTML = lines[i].map((w) => `<span class="w">${w}<b>${w}</b></span>`).join(" ");
        next.textContent = lines[i + 1].join(" ");
      };
      const sing = (n) => qa(now, ".w").forEach((w, i) => w.classList.toggle("is-sung", i < n));
      return {
        rest: () => snap(strip, () => {
          strip.classList.remove("is-leaving", "is-coming");
          lock.classList.remove("is-in");
          show(0);
        }),
        steps: [
          ...each(lines[0].length, 260, sing),
          [520, () => strip.classList.add("is-leaving")],
          [240, () => snap(strip, () => {
            strip.classList.replace("is-leaving", "is-coming");
            show(1);
          })],
          [30, () => strip.classList.remove("is-coming")],
          [300, () => lock.classList.add("is-in")],
          ...each(lines[1].length, 260, sing),
        ],
      };
    },
  });

  // A room: two friends join with its code, everyone's song in step, and
  // one of them writes.
  acts.push({
    card: "Listen with friends",
    art: (card) => {
      const people = [["You", 330], ["Ana", 190], ["Bo", 40]];
      const bars = "<b><s></s><s></s><s></s></b>";
      const el = put(card, art("room", `
        <div class="ta-row"><span class="ta-pill is-accent">${use("i-people")}Room K7M2QX</span><small data-count></small></div>
        <ul class="ta-folk">${people.map(([n, h]) => `<li><i style="--h: ${h}">${n[0]}</i><small>${n}</small>${bars}</li>`).join("")}</ul>
        <p class="ta-say"><strong>Ana</strong>this one again, please</p>`));
      const count = q(el, "[data-count]");
      const folk = qa(el, ".ta-folk li");
      const say = q(el, ".ta-say");
      const here = (n) => () => {
        folk.forEach((f, i) => f.classList.toggle("is-in", i < n));
        count.textContent = n > 1 ? `${n} in step` : "Waiting for friends";
      };
      return {
        rest: () => snap(el, () => {
          here(1)();
          say.classList.remove("is-in");
        }),
        steps: [[900, here(2)], [700, here(3)], [1100, () => say.classList.add("is-in")]],
      };
    },
  });

  // A TV whose remote moves the focus from cover to cover, and a phone
  // where a song is swiped to like it.
  acts.push({
    card: "On your phone and TV",
    art: (card) => {
      const covers = ["#52e4ea", "#7769d3", "#ec8051", "#d96472"];
      const song = (t, c, more = "") => `<span class="ta-song"><span class="ta-cover" style="--tint: ${c}"></span><small>${t}</small>${more}</span>`;
      const el = put(card, art("devices", `
        <div class="ta-tv"><small>Listen again</small><div class="ta-shelf"><span class="ta-focus"></span>${covers.map((c) => `<span class="ta-cover" style="--tint: ${c}"></span>`).join("")}</div><i></i></div>
        <div class="ta-phone"><small>Library</small>${song("Neon Tide", covers[0])}<span class="ta-swipe">${use("i-heart", 13)}${song("Slow Static", covers[1])}</span>${song("Postcards", covers[2])}<i></i></div>`));
      const shelf = q(el, ".ta-shelf");
      const swipe = q(el, ".ta-swipe");
      const focus = (i) => () => shelf.style.setProperty("--at", i);
      return {
        rest: () => snap(el, () => {
          focus(0)();
          swipe.classList.remove("is-open", "is-liked");
        }),
        steps: [
          [700, focus(1)], [650, focus(2)],
          [800, () => swipe.classList.add("is-open")],
          [420, () => swipe.classList.add("is-liked")],
          [700, () => swipe.classList.remove("is-open")],
          [500, focus(3)],
        ],
        again: [[0, focus(0)], [0, () => swipe.classList.remove("is-liked")]],
        // The song liked, which the row covers once it's let go.
        end: () => {
          focus(3)();
          swipe.classList.add("is-open", "is-liked");
        },
      };
    },
  });

  // A private session turned on: the next song plays, and the history
  // stays as it was.
  acts.push({
    card: "Private session",
    art: (card) => {
      const el = put(card, art("private", `
        <p class="ta-head">${use("i-private", 13)}Private session${toggle}</p>
        <div class="ta-np ta-row"><span class="ta-cover"></span><span class="ta-text ta-flip"><strong></strong><small>Playing now</small></span></div>
        <div class="ta-hist"><small></small><ul><li>Glass Garden</li><li>Paper Planets</li><li>Kitsune Run</li></ul></div>`));
      const flip = q(el, ".ta-flip");
      const title = q(flip, "strong");
      const cover = q(el, ".ta-cover");
      const hist = q(el, ".ta-hist small");
      const on = (is) => () => {
        el.classList.toggle("is-on", is);
        hist.textContent = is ? "Your history stays as it was" : "Your history";
      };
      const play = (t, c) => {
        title.textContent = t;
        cover.style.setProperty("--tint", c);
      };
      // The next song comes in.
      const next = (wait, t, c) => [
        [wait, () => flip.classList.add("is-leaving")],
        [200, () => snap(flip, () => {
          flip.classList.replace("is-leaving", "is-coming");
          play(t, c);
        })],
        [30, () => flip.classList.remove("is-coming")],
      ];
      return {
        rest: () => snap(el, () => {
          on(false)();
          flip.classList.remove("is-leaving", "is-coming");
          play("Glass Garden", "#92d369");
        }),
        steps: [[1000, on(true)], ...next(900, "Neon Tide", "#52e4ea"), ...next(1500, "Slow Static", "#7769d3"), [900, () => {}]],
      };
    },
  });

  // A line lit word by word, then the next one rising into its place, with
  // its romaji and its translation.
  acts.push({
    card: "Lyrics in your language",
    art: (card) => {
      const el = put(card, art("lyrics", `
        <div class="ta-lyr-top"><span class="ta-pill">${use("i-lyrics")}Lyrics</span><span class="ta-pill is-accent">Romaji · English</span></div>
        <div class="ta-lyr"><p class="ly ly-past"></p><p class="ly ly-now"></p><p class="ly ly-roman"></p><p class="ly ly-trans"></p></div>`));
      const box = q(el, ".ta-lyr");
      const [past, now, roman, trans] = box.children;
      const lines = [
        { past: "朝ごはんを食べた", words: ["今日は", "いい", "天気"], roman: "kyō wa ii tenki", trans: "The weather is nice today" },
        { past: "今日はいい天気", words: ["散歩に", "行こう"], roman: "sanpo ni ikō", trans: "Let's go for a walk" },
      ];
      const show = (l) => {
        past.textContent = l.past;
        now.innerHTML = l.words.map((w) => `<span class="w">${w}<b>${w}</b></span>`).join("");
        roman.textContent = l.roman;
        trans.textContent = l.trans;
      };
      const sing = (n) => () => qa(now, ".w").forEach((w, i) => w.classList.toggle("is-sung", i < n));
      // The lines leave upwards, and the next ones rise into their place.
      const next = (wait, l) => [
        [wait, () => box.classList.add("is-leaving")],
        [250, () => snap(box, () => {
          box.classList.remove("is-leaving");
          box.classList.add("is-coming");
          show(l);
        })],
        [30, () => box.classList.remove("is-coming")],
      ];
      return {
        rest: () => snap(box, () => {
          box.classList.remove("is-leaving", "is-coming");
          show(lines[0]);
        }),
        steps: [[450, sing(1)], [380, sing(2)], [420, sing(3)], ...next(700, lines[1]), [560, sing(1)], [460, sing(2)]],
        again: next(0, lines[0]),
      };
    },
  });

  // An episode picked up where the phone left it, a little faster.
  acts.push({
    card: "Podcasts",
    art: (card) => {
      const total = 34 * 60 + 10;
      const left = 21 * 60 + 40;
      const el = put(card, art("pod", `
        <div class="ta-row"><span class="ta-cover ta-cover-pod"></span><span class="ta-text"><strong>Small Hours</strong><small>Episode 12 · made up for this page</small></span><span class="ta-chip">1×</span></div>
        <span class="ta-note">${use("i-mic")}<span></span></span>
        <div class="ta-bar"><i></i></div>
        <div class="ta-time"><span></span><span></span></div>`));
      const chip = q(el, ".ta-chip");
      const note = q(el, ".ta-note");
      const said = q(note, "span");
      const bar = q(el, ".ta-bar");
      const [now, rem] = qa(el, ".ta-time span");
      const at = (s) => {
        bar.style.setProperty("--ta-fill", (s / total).toFixed(4));
        now.textContent = clock(s);
        rem.textContent = `-${clock(total - s)}`;
      };
      return {
        rest: () => snap(el, () => {
          at(left);
          chip.textContent = "1×";
          chip.classList.remove("is-pop");
          note.classList.remove("is-on", "is-pop");
          said.textContent = `Left off at ${clock(left)} on your phone`;
        }),
        steps: [
          [700, () => {
            note.classList.add("is-on");
            said.textContent = `Picked up here at ${clock(left)}`;
            pop(note);
          }],
          [500, () => {
            chip.textContent = "1.2×";
            pop(chip);
          }],
          ...each(24, 110, (i) => at(left + i * 3)),
        ],
      };
    },
  });

  // A mix downloading: its songs ticked off one by one, and a bar of ticks
  // filling.
  acts.push({
    card: "Downloads",
    art: (card) => {
      const songs = ["Slow Static", "Kitsune Run", "Glass Garden"];
      const el = put(card, art("dl", `
        <div class="ta-row"><span class="ta-cover ta-cover-mix"></span><span class="ta-text"><strong>Night Drive mix</strong><small data-state></small></span><span class="ta-pct" data-percent></span></div>
        <ul class="ta-list">${songs.map((s) => `<li><span>${s}</span><span class="ta-ring"></span>${check}</li>`).join("")}</ul>
        <div class="ta-ticks">${"<i></i>".repeat(20)}</div>`));
      const state = q(el, "[data-state]");
      const percent = q(el, "[data-percent]");
      const rows = qa(el, ".ta-list li");
      const ticks = qa(el, ".ta-ticks i");
      // to shows n percent: two of the five songs had come at 40%, and each
      // of the others comes with 20% more.
      const to = (n) => {
        const done = Math.floor((n - 40) / 20);
        percent.textContent = `${n}%`;
        ticks.forEach((t, i) => t.classList.toggle("is-on", i < n / 5));
        rows.forEach((r, i) => {
          r.classList.toggle("is-done", i < done);
          r.classList.toggle("is-now", i === done);
        });
        state.textContent = n === 100 ? "Plays without the network" : `${2 + done} of 5 songs`;
      };
      return { rest: () => snap(el, () => to(40)), steps: each(12, 170, (i) => to(40 + i * 5)) };
    },
  });

  // The layouts, one after another, over a sketch of the app in each.
  acts.push({
    card: "Layouts",
    art: (card) => {
      const looks = ["blend", "expressive", "crate", "glass"];
      const el = put(card, art("layouts", `${seg(["Blend", "Expressive", "Crate", "Glass"])}
        <div class="ta-looks">${looks.map((l) => `<span class="ta-look" data-l="${l}"><i class="s"></i><i class="h"></i>${'<i class="c"></i>'.repeat(6)}<i class="p"></i></span>`).join("")}</div>`));
      const control = q(el, ".ta-seg");
      const sketches = qa(el, ".ta-look");
      const show = (i) => () => {
        segTo(control, i);
        sketches.forEach((s, j) => s.classList.toggle("is-shown", j === i));
      };
      return {
        rest: () => snap(el, show(0)),
        steps: [[1700, show(1)], [2100, show(2)], [2100, show(3)]],
        again: [[0, show(0)]],
        end: show(0),
      };
    },
  });

  // Stereo, then the 5.1 button and all six channels.
  acts.push({
    card: "5.1 surround",
    art: (card) => {
      const channels = [["L", 0.8, 760], ["R", 0.75, 820], ["C", 0.9, 700], ["LFE", 0.6, 980], ["Ls", 0.55, 880], ["Rs", 0.6, 940]];
      const el = put(card, art("surround", `${seg(["Stereo", "5.1"])}
        <div class="ta-chans">${channels.map(([c, lv, dur], i) => `<span class="ch" style="--lv: ${lv}; --dur: ${dur}ms; --i: ${i}"><b><s></s></b><small>${c}</small></span>`).join("")}</div>`));
      const control = q(el, ".ta-seg");
      const chans = qa(el, ".ch");
      const on = (n) => () => chans.forEach((c, i) => c.classList.toggle("is-on", i < n));
      const stereo = () => {
        segTo(control, 0);
        on(2)();
      };
      return {
        rest: () => snap(el, stereo),
        steps: [[1200, () => segTo(control, 1)], [160, on(3)], [110, on(4)], [110, on(5)], [110, on(6)]],
        again: [[0, stereo]],
      };
    },
  });

  // The devices coming in, the TV picked, and the cast under way.
  const glyphs = {
    laptop: '<svg viewBox="0 0 16 16"><path d="M3 3.5h10v7H3zM1.5 12.5h13" /></svg>',
    tv: '<svg viewBox="0 0 16 16"><path d="M1.5 3h13v8.5h-13zM5.5 14h5" /></svg>',
    speaker: '<svg viewBox="0 0 16 16"><path d="M4 1.5h8v13H4z" /><circle cx="8" cy="9.5" r="2.2" /></svg>',
  };
  acts.push({
    card: "Casting",
    art: (card) => {
      const el = put(card, art("cast", `
        <p class="ta-head">${use("i-cast", 13)}Play on</p>
        <div class="ta-devwrap"><span class="ta-sel"></span><ul class="ta-devs">
          <li>${glyphs.laptop}This computer</li>
          <li>${glyphs.tv}Living room TV<span class="ta-pulse"></span></li>
          <li>${glyphs.speaker}Kitchen speaker</li>
        </ul></div>
        <p class="ta-toast">${use("i-cast", 13)}Casting to Living room TV</p>`));
      const wrap = q(el, ".ta-devwrap");
      const devices = qa(el, ".ta-devs li");
      const toast = q(el, ".ta-toast");
      const pick = (i) => () => {
        wrap.style.setProperty("--at", i);
        devices.forEach((d, j) => d.classList.toggle("is-picked", i > 0 && j === i));
      };
      return {
        rest: () => snap(el, () => {
          wrap.classList.remove("is-in");
          toast.classList.remove("is-in");
          pick(0)();
        }),
        steps: [[350, () => wrap.classList.add("is-in")], [1100, pick(1)], [650, () => toast.classList.add("is-in")]],
        // The devices stay as it plays again: they come in as the card
        // does.
        again: [[0, () => toast.classList.remove("is-in")], [450, pick(0)]],
      };
    },
  });

  // The notch widening with the cover and the bars, then opening into the
  // player.
  acts.push({
    card: "A player around the notch",
    art: (card) => {
      const cover = `${document.documentElement.dataset.root || ""}assets/covers/cover-1.webp`;
      const el = put(card, art("notch", `
        <div class="ta-menubar"><span><i></i><i></i><i></i></span><span><i></i><i></i></span></div>
        <div class="ta-shape">
          <span class="ta-mini"><img src="${cover}" width="18" height="18" alt="" loading="lazy" /><b><s></s><s></s><s></s><s></s></b></span>
          <div class="ta-panel">
            <div class="ta-row"><img src="${cover}" width="36" height="36" alt="" loading="lazy" /><span class="ta-text"><strong>Neon Tide</strong><small>Kaori Ume</small></span></div>
            <div class="ta-bar"><i></i></div>
            <p>A wave of light across the bay</p>
          </div>
        </div>`));
      const shape = q(el, ".ta-shape");
      const bar = q(el, ".ta-bar");
      const fill = (f) => bar.style.setProperty("--ta-fill", f.toFixed(2));
      return {
        rest: () => snap(el, () => {
          shape.classList.remove("is-wide", "is-open");
          fill(0.3);
        }),
        steps: [[700, () => shape.classList.add("is-wide")], [1500, () => shape.classList.add("is-open")], ...each(8, 260, (i) => fill(0.3 + i * 0.03))],
        again: [[0, () => shape.classList.remove("is-open")], [700, () => shape.classList.remove("is-wide")]],
      };
    },
  });

  // A gauge whose needle steps up from normal speed to three times.
  acts.push({
    card: "Speed",
    art: (card) => {
      // The needle's angle for each speed: a fifth of the speed at the left
      // end, three times at the right.
      const angle = { 0.2: -90, 1: -50, 1.25: -28, 1.5: -8, 2: 30, 3: 90 };
      const ticks = Object.values(angle)
        .map((a) => {
          const r = (a * Math.PI) / 180;
          const at = (d) => `${(75 + d * Math.sin(r)).toFixed(1)} ${(78 - d * Math.cos(r)).toFixed(1)}`;
          return `<path class="tick" d="M${at(50)} L${at(55)}" />`;
        })
        .join("");
      const el = put(card, art("speed", `
        <div class="ta-gauge"><svg viewBox="0 0 150 84"><path class="track" d="M13 78 A62 62 0 0 1 137 78" />${ticks}</svg><span class="ta-needle"></span><span class="ta-hub"></span></div>
        <div class="ta-ends"><span>0.2×</span><span class="ta-val"></span><span>3×</span></div>`));
      const needle = q(el, ".ta-needle");
      const value = q(el, ".ta-val");
      const set = (s) => {
        needle.style.setProperty("--a", `${angle[s]}deg`);
        value.textContent = `${s}×`;
      };
      const to = (s) => () => {
        set(s);
        pop(value);
      };
      return {
        rest: () => snap(el, () => {
          set(1);
          value.classList.remove("is-pop");
        }),
        steps: [[700, to(1.25)], [650, to(1.5)], [650, to(2)], [650, to(3)]],
        again: [[0, to(1)]],
      };
    },
  });

  // Songs one after another, nothing between them: the playhead fills a
  // song to its end and goes on into the next at once, as its title takes
  // the place of the last one's.
  acts.push({
    card: "No ads",
    art: (card) => {
      const songs = [["Neon Tide", "Kaori Ume", 190, "#52e4ea"], ["Slow Static", "Mira Vale", 178, "#7769d3"], ["Paper Planets", "Velvet Ferries", 204, "#ec8051"]];
      const el = put(card, art("noads", `
        <div class="ta-row"><span class="ta-cover"></span><span class="ta-text"><strong></strong><small></small></span></div>
        <div class="ta-strip">${songs.map(([, , s, c]) => `<span class="ta-part" style="--grow: ${s}; --tint: ${c}"></span>`).join("")}<span class="ta-ph"></span></div>
        <div class="ta-lens">${songs.map(([, , s]) => `<small style="--grow: ${s}">${clock(s)}</small>`).join("")}</div>`));
      const strip = q(el, ".ta-strip");
      const parts = qa(el, ".ta-part");
      const head = q(el, ".ta-ph");
      const cover = q(el, ".ta-cover");
      const [title, artist] = [q(el, ".ta-text strong"), q(el, ".ta-text small")];
      const glide = 1600;
      // fill plays f of song i, gliding there in ms: its part fills, and the
      // playhead moves to where it got, as a share of the strip.
      const fill = (i, f, ms) => () => {
        const at = (parts[i].offsetLeft + f * parts[i].offsetWidth) / Math.max(strip.clientWidth, 1);
        for (const e of [parts[i], head]) e.style.setProperty("--glide", `${ms}ms`);
        parts[i].style.setProperty("--fill", f);
        head.style.setProperty("--at", at);
      };
      const now = (i) => () => {
        [title.textContent, artist.textContent] = songs[i];
        cover.style.setProperty("--tint", songs[i][3]);
        parts.forEach((p, j) => p.classList.toggle("is-now", j === i));
      };
      return {
        rest: () =>
          snap(el, () => {
            now(0)();
            parts.forEach((p) => p.style.setProperty("--fill", 0));
            fill(0, 0, 0)();
          }),
        steps: [[400, fill(0, 1, glide)], [glide, now(1)], [0, fill(1, 1, glide)], [glide, now(2)], [0, fill(2, 0.6, glide)]],
      };
    },
  });

  // Another computer of the network paired with its code of 6 digits, then
  // played from here: its song, its progress, play and pause.
  acts.push({
    card: "Remote control",
    art: (card) => {
      const code = "482916";
      const el = put(card, art("remote", `
        <div class="ta-rwrap">
          <div class="ta-rpane">
            <small>${use("i-remote")}Studio PC</small>
            <div class="ta-code">${"<b></b>".repeat(code.length)}</div>
            <span class="ta-rstate">${check}<span data-state></span></span>
          </div>
          <span class="ta-rlink"><i></i></span>
          <div class="ta-rpane ta-rctl">
            <small>${use("i-cast")}Playing on Studio PC</small>
            <div class="ta-row"><span class="ta-cover"></span><span class="ta-text"><strong>Neon Tide</strong><small>Kaori Ume</small></span><span class="ta-pp">${use("i-play", 14)}</span></div>
            <div class="ta-bar"><i></i></div>
          </div>
        </div>`));
      const digits = qa(el, ".ta-code b");
      const state = q(el, ".ta-rstate");
      const said = q(el, "[data-state]");
      const pp = q(el, ".ta-pp use");
      const bar = q(el, ".ta-bar");
      const type = (n) => digits.forEach((d, i) => {
        d.textContent = i < n ? code[i] : "";
        d.classList.toggle("is-on", i < n);
      });
      const paired = (on) => () => {
        el.classList.toggle("is-paired", on);
        state.classList.toggle("is-done", on);
        said.textContent = on ? "Paired" : "Pair with this code";
      };
      const playing = (on) => () => pp.setAttribute("href", on ? "#i-pause" : "#i-play");
      const fill = (f) => () => bar.style.setProperty("--ta-fill", f);
      return {
        rest: () => snap(el, () => {
          type(0);
          paired(false)();
          playing(false)();
          fill(0.08)();
        }),
        steps: [...each(code.length, 170, type), [500, paired(true)], [650, playing(true)], [250, fill(0.32)], [900, fill(0.56)], [900, playing(false)]],
      };
    },
  });

  // An assistant asked for something calm: its words, MixMusic's play
  // that it calls, and the toast of what it played.
  acts.push({
    card: "AI assistants",
    art: (card) => {
      const ask = "Play something calm to read to";
      const el = put(card, art("ai", `
        <p class="ta-ask"><span data-typed></span><i class="ta-caret"></i></p>
        <p class="ta-call"><span class="ta-pill is-accent">${use("i-spark")}play</span><small>Slow Static · Mira Vale</small></p>
        <p class="ta-toast">${use("i-spark", 13)}Your assistant played Slow Static</p>`));
      const typed = q(el, "[data-typed]");
      const call = q(el, ".ta-call");
      const toast = q(el, ".ta-toast");
      const type = (n) => (typed.textContent = ask.slice(0, n));
      return {
        rest: () => snap(el, () => {
          type(0);
          call.classList.remove("is-in");
          toast.classList.remove("is-in");
        }),
        steps: [...each(ask.length, 45, type), [500, () => call.classList.add("is-in")], [700, () => toast.classList.add("is-in")]],
      };
    },
  });

  // A year looked back at: its minutes counting up, then the top artists.
  acts.push({
    card: "Your year",
    art: (card) => {
      const minutes = 12480;
      const top = ["Kaori Ume", "Mira Vale", "Velvet Ferries"];
      const el = put(card, art("year", `
        <span class="ta-pill is-accent">${use("i-year")}Your year · 2025</span>
        <p class="ta-mins"><strong data-minutes></strong><small>minutes listened</small></p>
        <ol class="ta-top">${top.map((a, i) => `<li><b>${i + 1}</b><span class="ta-av" style="--h: ${190 + i * 70}"></span>${a}</li>`).join("")}</ol>`));
      const count = q(el, "[data-minutes]");
      const rows = qa(el, ".ta-top li");
      // to shows the count after i of 10 steps, slowing as it ends.
      const to = (i) => (count.textContent = Math.round(minutes * (1 - (1 - i / 10) ** 3)).toLocaleString("en-US"));
      const show = (n) => rows.forEach((r, i) => r.classList.toggle("is-in", i < n));
      return {
        rest: () => snap(el, () => {
          to(0);
          show(0);
        }),
        steps: [...each(10, 90, to), ...each(top.length, 220, show)],
      };
    },
  });

  // A song of this computer beside the services' songs, and its album
  // filled in.
  acts.push({
    card: "Music on your computer",
    art: (card) => {
      const album = "Night Drive";
      const songs = [
        ["Neon Tide", "Kaori Ume", `${use("i-folder")}FLAC`, "#52e4ea"],
        ["Slow Static", "Mira Vale", "YouTube Music", "#7769d3"],
        ["Paper Planets", "Velvet Ferries", "Spotify", "#ec8051"],
      ];
      const el = put(card, art("local", `
        <div class="ta-lwrap">
          <ul class="ta-lib">${songs.map(([t, a, s, c], i) => `<li><span class="ta-cover" style="--tint: ${c}"></span><span class="ta-text"><strong>${t}</strong><small>${a}</small></span><span class="ta-src${i ? "" : " is-file"}">${s}</span></li>`).join("")}</ul>
          <div class="ta-edit">
            <small>Edit info</small>
            <span class="ta-field"><small>Title</small><b>Neon Tide</b></span>
            <span class="ta-field is-on"><small>Album</small><b><span data-typed></span><i class="ta-caret"></i></b></span>
            <span class="ta-saved">${check}<span>Saved to the file</span></span>
          </div>
        </div>`));
      const rows = qa(el, ".ta-lib li");
      const edit = q(el, ".ta-edit");
      const typed = q(el, "[data-typed]");
      const saved = q(el, ".ta-saved");
      const by = q(rows[0], "small");
      const type = (n) => (typed.textContent = album.slice(0, n));
      const save = (on) => () => {
        saved.classList.toggle("is-done", on);
        by.textContent = on ? `Kaori Ume · ${album}` : "Kaori Ume";
      };
      return {
        rest: () => snap(el, () => {
          rows.forEach((r) => r.classList.remove("is-in"));
          edit.classList.remove("is-in");
          type(0);
          save(false)();
        }),
        steps: [[300, () => rows.forEach((r) => r.classList.add("is-in"))], [900, () => edit.classList.add("is-in")], ...each(album.length, 70, type), [450, save(true)]],
      };
    },
  });

  // The marketplace: Spectrum installed, and its bars on now playing.
  acts.push({
    card: "Add a plugin",
    art: (card) => {
      const items = [["i-puzzle", "Sleep Timer", "Plugin"], ["i-puzzle", "Spectrum", "Plugin"], ["i-palette", "Neon Nights", "Theme"]];
      const bars = Array.from({ length: 18 }, (_, i) => `<s style="--lv: ${(0.35 + ((i * 37) % 60) / 100).toFixed(2)}; --dur: ${520 + ((i * 53) % 400)}ms; animation-delay: -${(i * 90) % 700}ms"></s>`).join("");
      const el = put(card, art("market", `
        <ul class="ta-items">${items.map(([icon, name, kind]) => `<li><span class="ta-ic">${use(icon, 14)}</span><span class="ta-text"><strong>${name}</strong><small>${kind}</small></span><span class="ta-btn"><span class="ta-lab">Install</span><i class="ta-spin"></i>${check}</span></li>`).join("")}</ul>
        <div class="ta-spectrum">${bars}</div>`), card.querySelector(":scope > .link"));
      const list = q(el, ".ta-items");
      const button = qa(el, ".ta-btn")[1];
      const label = q(button, ".ta-lab");
      const spectrum = q(el, ".ta-spectrum");
      const fresh = () => {
        button.classList.remove("is-press", "is-busy", "is-done");
        label.textContent = "Install";
      };
      return {
        rest: () => snap(el, () => {
          list.classList.remove("is-in");
          spectrum.classList.remove("is-in");
          fresh();
        }),
        steps: [
          [300, () => list.classList.add("is-in")],
          [1100, () => button.classList.add("is-press")],
          [160, () => button.classList.replace("is-press", "is-busy")],
          [1000, () => {
            button.classList.replace("is-busy", "is-done");
            label.textContent = "Enabled";
          }],
          [350, () => spectrum.classList.add("is-in")],
        ],
        // The list stays as it plays again: it comes in as the card does.
        again: [[0, () => spectrum.classList.remove("is-in")], [450, () => snap(button, fresh)]],
      };
    },
  });

  // How long a picture shows how it ends, how long it rests before it plays
  // again, and how far apart cards that come into the window together start,
  // in milliseconds.
  const hold = 1800;
  const pause = 900;
  const apart = 300;

  // Each card's picture, and the round it plays again and again.
  const cards = [];
  for (const act of acts) {
    // A page in another language keeps a heading's English in data-en
    // (tools/sitefinish).
    const card = qa(document, ".bento .tile, .columns .column").find((c) => {
      const h = c.querySelector("h3");
      return (h?.dataset.en || h?.textContent.trim()) === act.card;
    });
    if (!card) continue;
    const { steps, rest, again = [[0, rest]], end } = act.art(card);
    rest();
    cards.push({ card, steps, rest, end, round: [...steps, [hold, () => {}], ...again, [pause, () => {}]] });
  }

  // Under reduced motion each picture shows how it ends, whatever is hovered.
  if (reduced()) {
    for (const { steps, rest, end } of cards) {
      if (end) end();
      else {
        rest();
        steps.forEach(([, change]) => change());
      }
    }
    return;
  }

  // A card plays while it is well in the window and the page is shown,
  // unless it's hovered or has the keyboard's focus: then it holds where it
  // is, and goes on from there. Out of the window it goes back to its start.
  const players = new Map();
  for (const { card, rest, round } of cards) {
    let next = 0; // the change of the round that comes next
    let timer = null;
    let delay = 0; // how long it waits before it starts, after the cards that came in with it
    const now = { seen: !("IntersectionObserver" in window), hovered: false, focused: false };
    const step = (extra) => {
      const [wait, change] = round[next];
      timer = setTimeout(() => {
        change();
        next = (next + 1) % round.length;
        step(0);
      }, wait + extra);
    };
    const update = () => {
      card.classList.toggle("is-playing", now.seen && !document.hidden);
      card.classList.toggle("is-held", now.hovered || now.focused);
      const plays = now.seen && !now.hovered && !now.focused && !document.hidden;
      if (plays && !timer) {
        step(next === 0 ? delay : 0);
        delay = 0;
      } else if (!plays && timer) {
        clearTimeout(timer);
        timer = null;
      }
    };
    const reset = () => {
      clearTimeout(timer);
      timer = null;
      next = 0;
      rest();
    };
    players.set(card, { now, update, reset, wait: (ms) => (delay = ms) });

    // A card takes the keyboard's focus, which holds it.
    card.setAttribute("data-act", "");
    card.tabIndex = 0;
    const hover = (on) => (e) => {
      if (e.pointerType === "touch") return;
      now.hovered = on;
      update();
    };
    card.addEventListener("pointerenter", hover(true));
    card.addEventListener("pointerleave", hover(false));
    card.addEventListener("focus", () => {
      now.focused = card.matches(":focus-visible");
      update();
    });
    card.addEventListener("blur", () => {
      now.focused = false;
      update();
    });
    update();
  }

  if ("IntersectionObserver" in window) {
    // Well in: two fifths of the card, or half the window's height of it.
    // Cards that come in together start apart, in the page's order.
    const seen = new IntersectionObserver(
      (entries) => {
        let together = 0;
        for (const e of entries) {
          const p = players.get(e.target);
          const was = p.now.seen;
          p.now.seen = e.isIntersecting && (e.intersectionRatio >= 0.4 || e.intersectionRect.height >= innerHeight / 2);
          if (!e.isIntersecting) p.reset();
          if (p.now.seen && !was) p.wait(together++ * apart);
          p.update();
        }
      },
      { threshold: [0, 0.2, 0.4, 0.6, 0.8] },
    );
    for (const card of players.keys()) seen.observe(card);
  }
  document.addEventListener("visibilitychange", () => players.forEach((p) => p.update()));
})();
