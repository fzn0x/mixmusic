// Make a theme in the browser (#1634). The form holds a theme.json; each
// change draws MixMusic in it at once, measures the pairs its words are read
// in, as MixMusic's own check does (internal/addons/contrast.go), and offers
// the nearest colour that reads for one that doesn't. Download gives its
// folder as a zip, and Copy link puts the whole theme in the address after
// the #, which a browser never sends: nothing leaves the browser until the
// listener opens it on GitHub. The rules are those of MixMusic's theme reader
// (internal/addons/manifest.go, facts.go), and its colours are read as
// MixMusic reads them (theme-colors.js); the marketplace asks more
// (tools/registry): every pair at 4.5:1, and an id of its own.
(() => {
  const d = document;
  const root = d.querySelector("[data-make]");
  const dataEl = d.getElementById("theme-data");
  if (!root || !dataEl) return;
  const starts = JSON.parse(dataEl.textContent).themes || [];
  const form = d.querySelector("[data-make-form]");
  const drawings = [...d.querySelectorAll(".make-preview .draw")];

  const KEYS = ["bg", "surface", "surface-2", "surface-3", "border", "text", "text-muted", "accent", "accent-text",
    "danger", "success", "youtube", "spotify", "tile-1", "tile-2", "tile-3", "tile-4", "tile-text"];
  const TAGS = ["calm", "colorful", "cool", "minimal", "monochrome", "nature", "neon", "pastel", "playful", "retro", "space", "warm"];
  const PAIRS = [
    { ink: "text", grounds: ["bg", "surface", "surface-2", "surface-3"] },
    { ink: "text-muted", grounds: ["bg", "surface", "surface-2"] },
    { ink: "danger", grounds: ["bg"] },
    { ink: "success", grounds: ["bg"] },
    { ink: "accent-text", grounds: ["accent"], fills: true },
    { ink: "tile-text", grounds: ["tile-1", "tile-2", "tile-3", "tile-4"], fills: true },
  ];
  const MIN = 4.5;
  const LICENSE = "MIT OR GPL-3.0-only";
  const COLOR_RE = /^(#[0-9a-fA-F]{3,8}|(?:rgb|rgba|hsl|hsla|oklch|oklab)\([0-9a-zA-Z.,%/ +-]{1,60}\)|transparent)$/;
  const FONT_RE = /^[A-Za-z0-9 ,"'_-]{1,200}$/;
  const ID_RE = /^[a-z0-9][a-z0-9-]{0,63}$/;
  const GENERIC = ["serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded", "math", "emoji", "fangsong"];

  // A colour as MixMusic reads it, in the form a theme may write it.
  const parse = (s) => (COLOR_RE.test(s) ? globalThis.MixMusicColors.parse(s) : null);
  const mix = (a, b, t) => {
    const f = (x, y) => Math.round(x + (y - x) * t);
    return { r: f(a.r, b.r), g: f(a.g, b.g), b: f(a.b, b.b), a: f(a.a, b.a) };
  };
  const over = (c, ground) => ({ ...mix(ground, { ...c, a: 255 }, c.a / 255), a: 255 });
  const lum = (c) => {
    const lin = (v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    return 0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b);
  };
  const contrast = (a, b) => {
    const [x, y] = [lum(a), lum(b)];
    return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
  };
  const hex = (c) => "#" + [c.r, c.g, c.b].map((v) => v.toString(16).padStart(2, "0")).join("");
  const apart = (a, b) => (a.r - b.r) ** 2 + (a.g - b.g) ** 2 + (a.b - b.b) ** 2;
  const WHITE = { r: 255, g: 255, b: 255, a: 255 };
  const BLACK = { r: 0, g: 0, b: 0, a: 255 };
  // The colour nearest to c that reads: c toward white or black, whichever
  // changes it less (colors.Nearest).
  const nearest = (c, reads) => {
    let best = null;
    let least = Infinity;
    for (const toward of [WHITE, BLACK]) {
      for (let i = 0; i <= 255; i++) {
        const shade = mix(c, toward, i / 255);
        if (!reads(shade)) continue;
        if (apart(c, shade) < least) [best, least] = [shade, apart(c, shade)];
        break;
      }
    }
    return best;
  };
  // A font list quoted again family by family, as the site's drawings take
  // it (tools/sitethemes), of the characters a font list may hold alone: a
  // quote, a backslash or a semicolon a link holds can't run on in the style.
  const fontList = (stack) => {
    const out = String(stack)
      .split(",")
      .map((f) => f.replace(/[^A-Za-z0-9 _-]/g, "").trim())
      .filter(Boolean)
      .map((f) => (GENERIC.includes(f.toLowerCase()) ? f.toLowerCase() : `'${f}'`));
    return out.length ? out.join(", ") : "Selawik, sans-serif";
  };
  const slug = (s) =>
    String(s)
      .normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 64);

  // The fields.
  const field = (name) => form.elements[name];
  const colors = {};
  const colorsEl = d.querySelector("[data-make-colors]");
  for (const key of KEYS) {
    const row = d.createElement("div");
    row.className = "make-color";
    row.innerHTML = `<label for="make-c-${key}">${key}</label><input type="color" id="make-c-${key}-pick" aria-label="${key}, picked" /><input id="make-c-${key}" class="make-color-text" autocomplete="off" spellcheck="false" />`;
    colorsEl.append(row);
    const [pick, text] = row.querySelectorAll("input");
    colors[key] = { pick, text };
    pick.addEventListener("input", () => {
      text.value = pick.value;
      changed();
    });
    text.addEventListener("input", changed);
  }
  const tagsEl = d.querySelector("[data-make-tags]");
  for (const tag of TAGS) {
    const label = d.createElement("label");
    label.innerHTML = `<input type="checkbox" name="tags" value="${tag}" /> ${tag}`;
    tagsEl.append(label);
  }
  const startEl = d.querySelector("[data-make-start]");
  for (const t of starts) startEl.add(new Option(`${t.name}${t.builtin ? "" : `, by ${t.author}`}`, t.id));

  let idTyped = false;
  field("id").addEventListener("input", () => {
    idTyped = true;
  });
  field("name").addEventListener("input", () => {
    if (!idTyped) field("id").value = slug(field("name").value);
  });
  form.addEventListener("input", (e) => {
    if (!e.target.closest(".make-color")) changed();
  });
  form.addEventListener("submit", (e) => e.preventDefault());

  // What the form holds, as theme.json has it.
  const manifest = () => {
    const m = {
      id: field("id").value.trim(),
      name: field("name").value.trim(),
      version: "1.0.0",
      author: field("author").value.trim(),
      description: field("description").value.trim(),
    };
    const tags = [...form.querySelectorAll("input[name=tags]:checked")].map((c) => c.value);
    if (tags.length) m.tags = tags;
    m.license = LICENSE;
    m.scheme = form.querySelector("input[name=scheme]:checked")?.value || "dark";
    m.colors = Object.fromEntries(KEYS.map((k) => [k, colors[k].text.value.trim()]));
    const fonts = {};
    if (field("body").value.trim()) fonts.body = field("body").value.trim();
    if (field("display").value.trim()) fonts.display = field("display").value.trim();
    if (Object.keys(fonts).length) m.fonts = fonts;
    if (field("radius").value !== "") m.radius = `${Math.max(0, Math.min(999, Math.round(Number(field("radius").value))))}px`;
    m.files = ["theme.json"];
    return m;
  };

  // Fills the form with a theme.json, or a theme to start from.
  const fill = (t, keepAbout) => {
    if (!keepAbout) {
      field("name").value = t.name || "";
      field("id").value = t.id || slug(t.name || "");
      field("author").value = t.author && !t.builtin ? t.author : field("author").value;
      field("description").value = t.description || "";
      const tags = Array.isArray(t.tags) ? t.tags : [];
      for (const c of form.querySelectorAll("input[name=tags]")) c.checked = tags.includes(c.value);
    }
    for (const r of form.querySelectorAll("input[name=scheme]")) r.checked = r.value === (t.scheme || "dark");
    for (const key of KEYS) {
      const v = (t.colors || {})[key] || "";
      colors[key].text.value = v;
    }
    field("body").value = (t.fonts || {}).body || "";
    field("display").value = (t.fonts || {}).display || "";
    field("radius").value = t.radius ? parseFloat(t.radius) : "";
    changed();
  };

  // The problems of m, which MixMusic's reader or the marketplace refuses.
  const problems = (m) => {
    const out = [];
    if (!m.name || m.name.length > 60) out.push("The name is needed, up to 60 characters.");
    if (!ID_RE.test(m.id)) out.push("The id is lowercase letters, digits and dashes, up to 64.");
    else if (m.id.startsWith("my-")) out.push("An id that starts with my- is of a look somebody saved: choose another.");
    else if (starts.some((t) => t.builtin && t.id === m.id)) out.push("A theme MixMusic comes with has this id: choose another.");
    if (!m.author) out.push("Your name is needed, as its author.");
    if (!m.description) out.push("A sentence on what it is is needed.");
    if ((m.tags || []).length > 4) out.push("A theme has four tags at most.");
    const bad = KEYS.filter((k) => !parse(m.colors[k]));
    if (bad.length) out.push(`Not a colour: ${bad.join(", ")}.`);
    for (const [k, v] of Object.entries(m.fonts || {})) if (!FONT_RE.test(v)) out.push(`The ${k === "body" ? "body" : "headings'"} typeface isn't a font list.`);
    return out;
  };

  // What the marketplace refuses besides, though MixMusic plays the theme: a
  // pair under 4.5:1, and an id another community theme has, whose file
  // GitHub won't make again.
  const marketProblems = (m, under) => {
    const out = [];
    if (under > 0) out.push(`${under} ${under === 1 ? "pair is" : "pairs are"} under 4.5:1: the marketplace takes a theme once every pair reads.`);
    if (starts.some((t) => !t.builtin && t.id === m.id)) out.push("A theme of the marketplace has this id: choose another.");
    return out;
  };

  const pairsEl = d.querySelector("[data-make-pairs]");
  const contrastStatus = d.querySelector("[data-make-contrast-status]");
  const problemsEl = d.querySelector("[data-make-problems]");
  const marketEl = d.querySelector("[data-make-market-problems]");
  const told = d.querySelector("[data-make-told]");
  const download = d.querySelector("[data-make-download]");
  const copy = d.querySelector("[data-make-link]");
  const github = d.querySelector("[data-make-github]");
  let tellTimer = 0;
  const lastGood = {};

  function changed() {
    const m = manifest();
    const parsed = Object.fromEntries(KEYS.map((k) => [k, parse(m.colors[k])]));
    // The pickers show each colour typed, as it shows over the ground.
    const bg = parsed.bg ? { ...parsed.bg, a: 255 } : BLACK;
    for (const key of KEYS) {
      const c = parsed[key];
      colors[key].text.setAttribute("aria-invalid", String(!c));
      if (c && d.activeElement !== colors[key].pick) colors[key].pick.value = hex(key === "bg" ? bg : over(c, bg));
    }
    // The drawing, in the last good value of a colour being typed.
    for (const k of KEYS) if (parsed[k]) lastGood[k] = m.colors[k];
    const decls = KEYS.filter((k) => lastGood[k]).map((k) => `--c-${k}: ${lastGood[k]}`);
    decls.push(`--f-body: ${fontList(m.fonts?.body || "")}`, `--f-display: ${fontList(m.fonts?.display || m.fonts?.body || "")}`, `--radius: ${m.radius || "8px"}`);
    for (const el of drawings) el.setAttribute("style", decls.join("; "));
    // The pairs.
    let under = 0;
    pairsEl.replaceChildren();
    if (KEYS.every((k) => parsed[k])) {
      const shown = { ...parsed, bg };
      for (const p of PAIRS) {
        const grounds = p.grounds.map((g) => over(shown[g], bg));
        p.grounds.forEach((g, i) => {
          const ground = grounds[i];
          const ink = over(shown[p.ink], ground);
          const ratio = Math.floor(contrast(ink, ground) * 100) / 100;
          const tr = d.createElement("tr");
          tr.innerHTML = `<th scope="row"><span class="swatch" style="background: ${hex(ink)}" aria-hidden="true"></span>${p.ink}</th><td><span class="swatch" style="background: ${hex(ground)}" aria-hidden="true"></span>${g}</td><td></td>`;
          const cell = tr.lastElementChild;
          cell.textContent = `${ratio.toFixed(2)}:1`;
          if (ratio < MIN) {
            under++;
            cell.append(", under 4.5:1");
            const fixes = [];
            const inkFix = nearest(ink, (c) => grounds.every((gr) => contrast(c, gr) >= MIN));
            if (inkFix) fixes.push([p.ink, inkFix]);
            if (p.fills || !inkFix) {
              const groundFix = nearest(ground, (gr) => contrast(over(shown[p.ink], gr), gr) >= MIN);
              if (groundFix) fixes.push([g, groundFix]);
            }
            for (const [key, c] of fixes) {
              const b = d.createElement("button");
              b.type = "button";
              b.className = "btn btn-text btn-small";
              b.textContent = `Use ${hex(c)} for ${key}`;
              b.addEventListener("click", () => {
                colors[key].text.value = hex(c);
                changed();
                colors[key].text.focus();
              });
              cell.append(" ", b);
            }
          }
          pairsEl.append(tr);
        });
      }
    }
    const list = problems(m);
    const items = (l) => l.map((p) => Object.assign(d.createElement("li"), { textContent: p }));
    problemsEl.replaceChildren(...items(list));
    download.disabled = copy.disabled = list.length > 0;
    // GitHub's page opens once the marketplace would take it too: until then
    // the link is no link, nor does it lead anywhere.
    const market = KEYS.every((k) => parsed[k]) ? marketProblems(m, under) : [];
    marketEl.replaceChildren(...items(market));
    const held = list.length > 0 || market.length > 0;
    github.setAttribute("aria-disabled", String(held));
    if (held) github.removeAttribute("href");
    else github.href = `https://github.com/fzn0x/mixmusic/new/main/community/themes?filename=${encodeURIComponent(`${m.id}/theme.json`)}&value=${encodeURIComponent(json(m))}`;
    // Told once the typing pauses.
    clearTimeout(tellTimer);
    tellTimer = setTimeout(() => {
      contrastStatus.textContent = !KEYS.every((k) => parsed[k])
        ? "Some colours can't be read yet."
        : under === 0
          ? "Every pair reads."
          : `${under} ${under === 1 ? "pair is" : "pairs are"} under 4.5:1.`;
    }, contrastStatus.textContent ? 500 : 0);
  }

  const json = (m) => JSON.stringify(m, null, 2) + "\n";

  // A zip of one folder and its theme.json, stored as it is.
  const crcTable = Array.from({ length: 256 }, (_, n) => {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    return c >>> 0;
  });
  const crc32 = (bytes) => {
    let c = 0xffffffff;
    for (const b of bytes) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8);
    return (c ^ 0xffffffff) >>> 0;
  };
  const zip = (name, content) => {
    const enc = new TextEncoder();
    const path = enc.encode(name);
    const data = enc.encode(content);
    const crc = crc32(data);
    // Now, as MS-DOS writes a time and a day.
    const now = new Date();
    const time = (now.getHours() << 11) | (now.getMinutes() << 5) | (now.getSeconds() >> 1);
    const date = ((now.getFullYear() - 1980) << 9) | ((now.getMonth() + 1) << 5) | now.getDate();
    const local = new DataView(new ArrayBuffer(30));
    local.setUint32(0, 0x04034b50, true);
    local.setUint16(4, 20, true);
    local.setUint16(6, 0x0800, true); // UTF-8 names
    local.setUint16(10, time, true);
    local.setUint16(12, date, true);
    local.setUint32(14, crc, true);
    local.setUint32(18, data.length, true);
    local.setUint32(22, data.length, true);
    local.setUint16(26, path.length, true);
    const central = new DataView(new ArrayBuffer(46));
    central.setUint32(0, 0x02014b50, true);
    central.setUint16(4, 20, true);
    central.setUint16(6, 20, true);
    central.setUint16(8, 0x0800, true);
    central.setUint16(12, time, true);
    central.setUint16(14, date, true);
    central.setUint32(16, crc, true);
    central.setUint32(20, data.length, true);
    central.setUint32(24, data.length, true);
    central.setUint16(28, path.length, true);
    const end = new DataView(new ArrayBuffer(22));
    end.setUint32(0, 0x06054b50, true);
    end.setUint16(8, 1, true);
    end.setUint16(10, 1, true);
    end.setUint32(12, 46 + path.length, true);
    end.setUint32(16, 30 + path.length + data.length, true);
    return new Blob([local, path, data, central, path, end], { type: "application/zip" });
  };

  download.addEventListener("click", () => {
    const m = manifest();
    const a = d.createElement("a");
    a.href = URL.createObjectURL(zip(`${m.id}/theme.json`, json(m)));
    a.download = `${m.id}.zip`;
    d.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
    told.textContent = `Downloaded ${m.id}.zip.`;
  });

  // The theme in the address, as base64url of its theme.json, and the one
  // the form last took from there, or put there.
  let opened = "";
  // Its encoding.
  const encode = (s) => btoa(String.fromCharCode(...new TextEncoder().encode(s))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  const decode = (s) => new TextDecoder().decode(Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0)));
  copy.addEventListener("click", async () => {
    // The address holds this theme now: the link that opened the page, pasted
    // again, opens it again.
    const link = encode(JSON.stringify(manifest()));
    opened = link;
    history.replaceState(null, "", `#t=${link}`);
    try {
      await navigator.clipboard.writeText(location.href);
      told.textContent = "The link is copied: it holds the whole theme.";
    } catch {
      told.textContent = "The address bar holds the link now: copy it from there.";
    }
  });

  // Another start keeps what one wrote of oneself, and of the theme.
  startEl.addEventListener("change", () => {
    const t = starts.find((s) => s.id === startEl.value);
    if (t) {
      idTyped = false;
      const tags = [...form.querySelectorAll("input[name=tags]:checked")].map((c) => c.value);
      fill({ ...t, name: `${t.name} remix`, id: slug(`${t.name} remix`), description: field("description").value, author: field("author").value, tags }, false);
    }
  });

  // The theme of a link, as the page opens, or as another is pasted in the
  // same tab: true once the form holds it.
  const fromAddress = () => {
    const at = location.hash.match(/^#t=([A-Za-z0-9_-]+)$/);
    if (!at || at[1] === opened) return false;
    opened = at[1];
    let shared = null;
    try {
      shared = JSON.parse(decode(at[1]));
    } catch {
      told.textContent = "The link's theme can't be read.";
      return false;
    }
    if (!shared || typeof shared !== "object" || Array.isArray(shared)) return false;
    idTyped = true;
    fill(shared, false);
    // It is none of the themes to start from.
    startEl.selectedIndex = -1;
    return true;
  };
  window.addEventListener("hashchange", fromAddress);

  root.hidden = false;
  if (!fromAddress()) {
    if (location.hash.startsWith("#t=")) told.textContent = "The link's theme can't be read: here is Mix instead.";
    const mix = starts.find((s) => s.id === "mix") || starts[0];
    if (mix) {
      startEl.value = mix.id;
      fill({ ...mix, name: `${mix.name} remix`, id: slug(`${mix.name} remix`), description: "", author: "" }, false);
    }
  }
})();
