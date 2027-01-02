// A theme's colours as MixMusic reads them (internal/colors.Parse), for the
// Make a theme page to take what the app takes and refuse what it refuses:
// a browser's own reading differs, and some browsers blur what a canvas
// gives back. internal/colors/testdata/parse.json holds the cases both agree
// on, which the Go tests and the site's tests check.
(() => {
  // strconv.ParseFloat's underscores: between digits, or after 0x.
  const underscoresOK = (s) => {
    let saw = "^";
    let i = 0;
    if (s[0] === "-" || s[0] === "+") s = s.slice(1);
    const hex = s.length >= 2 && s[0] === "0" && s[1] === "x";
    if (hex) {
      i = 2;
      saw = "0";
    }
    for (; i < s.length; i++) {
      const c = s[i];
      if ((c >= "0" && c <= "9") || (hex && c >= "a" && c <= "f")) {
        saw = "0";
        continue;
      }
      if (c === "_") {
        if (saw !== "0") return false;
        saw = "_";
        continue;
      }
      if (saw === "_") return false;
      saw = "!";
    }
    return saw !== "_";
  };

  // strconv.ParseFloat, lowercase: a decimal, or a hexadecimal with a binary
  // exponent. Out of range, infinite or NaN, it is no number: null.
  const float = (s) => {
    if (s.includes("_")) {
      if (!underscoresOK(s)) return null;
      s = s.replace(/_/g, "");
    }
    if (/^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/.test(s)) {
      const v = Number(s);
      return Number.isFinite(v) ? v : null;
    }
    const h = /^([+-]?)0x([0-9a-f]*)(?:\.([0-9a-f]*))?p([+-]?\d+)$/.exec(s);
    if (!h || (h[2] === "" && !h[3])) return null;
    let v = h[2] ? parseInt(h[2], 16) : 0;
    const frac = h[3] || "";
    for (let i = 0; i < frac.length; i++) v += parseInt(frac[i], 16) / 16 ** (i + 1);
    // Zero is zero at any exponent, and the exponent goes in two halves: 2 to
    // the whole of one can be infinite where the value isn't.
    if (v !== 0) {
      const e = Number(h[4]);
      const half = Math.trunc(e / 2);
      v = v * 2 ** half * 2 ** (e - half);
    }
    if (h[1] === "-") v = -v;
    return Number.isFinite(v) ? v : null;
  };

  // A number, which may end in %.
  const number = (s) => {
    s = s.trim();
    const pct = s.endsWith("%");
    const v = float(pct ? s.slice(0, -1) : s);
    return v === null ? null : { v, pct };
  };

  // A hue in degrees; grad before rad, which it ends with.
  const UNITS = [
    ["deg", 1],
    ["turn", 360],
    ["grad", 0.9],
    ["rad", 180 / Math.PI],
  ];
  const angle = (s) => {
    let scale = 1;
    for (const [suffix, by] of UNITS) {
      if (s.endsWith(suffix)) {
        s = s.slice(0, -suffix.length);
        scale = by;
        break;
      }
    }
    const v = float(s);
    if (v === null) return null;
    const h = v * scale;
    return Number.isFinite(h) ? h : null;
  };

  // The arguments of a colour function, split at commas or spaces, with an
  // alpha after a slash or as a fourth.
  const args = (s) => {
    let alpha = 1;
    const at = s.indexOf("/");
    const main = at < 0 ? s : s.slice(0, at);
    let parts = main.split(/[, ]/).filter(Boolean);
    let a = "";
    if (at >= 0) a = s.slice(at + 1).trim();
    else if (parts.length === 4) [a, parts] = [parts[3], parts.slice(0, 3)];
    if (a !== "") {
      const n = number(a);
      if (!n) return null;
      alpha = n.pct ? n.v / 100 : n.v;
    }
    return { parts, alpha };
  };

  const clamp01 = (v) => Math.min(Math.max(v, 0), 1);
  const unit = (v) => Math.round(clamp01(v) * 255);

  const hsl = (h, s, l) => {
    h = ((((h % 360) + 360) % 360) / 360);
    s = clamp01(s);
    l = clamp01(l);
    if (s === 0) return [l, l, l];
    const q = l >= 0.5 ? l + s - l * s : l * (1 + s);
    const p = 2 * l - q;
    const hue = (t) => {
      t = (t + 1) % 1;
      if (t < 1 / 6) return p + (q - p) * 6 * t;
      if (t < 0.5) return q;
      if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
      return p;
    };
    return [hue(h + 1 / 3), hue(h), hue(h - 1 / 3)];
  };

  const oklab = (L, a, b) => {
    let l = L + 0.3963377774 * a + 0.2158037573 * b;
    let m = L - 0.1055613458 * a - 0.0638541728 * b;
    let s = L - 0.0894841775 * a - 1.291485548 * b;
    [l, m, s] = [l * l * l, m * m * m, s * s * s];
    const gamma = (c) => (c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055);
    return [
      gamma(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
      gamma(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
      gamma(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s),
    ];
  };

  const hex = (h) => {
    if (h.length === 3 || h.length === 4) h = [...h].map((c) => c + c).join("");
    else if (h.length !== 6 && h.length !== 8) return null;
    if (!/^[0-9a-f]+$/.test(h)) return null;
    if (h.length === 6) h += "ff";
    const n = (i) => parseInt(h.slice(i, i + 2), 16);
    return { r: n(0), g: n(2), b: n(4), a: n(6) };
  };

  // parse reads a colour as themes write it, as {r, g, b, a} from 0 to 255,
  // or null.
  const parse = (raw) => {
    const s = String(raw).trim().toLowerCase();
    if (s === "transparent") return { r: 0, g: 0, b: 0, a: 0 };
    if (s.startsWith("#")) return hex(s.slice(1));
    const open = s.indexOf("(");
    if (open < 0 || !s.endsWith(")")) return null;
    const name = s.slice(0, open);
    const got = args(s.slice(open + 1, -1));
    if (!got || got.parts.length !== 3) return null;
    const [p0, p1, p2] = got.parts;
    let rgb;
    switch (name) {
      case "rgb":
      case "rgba": {
        const vals = [];
        for (const p of got.parts) {
          const n = number(p);
          if (!n) return null;
          vals.push((n.pct ? n.v * (255 / 100) : n.v) / 255); // as Go, in its order
        }
        rgb = vals;
        break;
      }
      case "hsl":
      case "hsla": {
        const h = angle(p0);
        const sat = number(p1);
        const lit = number(p2);
        if (h === null || !sat || !lit) return null;
        rgb = hsl(h, sat.v / 100, lit.v / 100);
        break;
      }
      case "oklch":
      case "oklab": {
        const l = number(p0);
        if (!l) return null;
        const L = l.pct ? l.v / 100 : l.v;
        let a;
        let b;
        if (name === "oklch") {
          const c = number(p1);
          const h = angle(p2);
          if (!c || h === null) return null;
          const chroma = c.pct ? c.v * (0.4 / 100) : c.v;
          [a, b] = [chroma * Math.cos((h * Math.PI) / 180), chroma * Math.sin((h * Math.PI) / 180)];
        } else {
          const x = number(p1);
          const y = number(p2);
          if (!x || !y) return null;
          a = x.pct ? x.v * (0.4 / 100) : x.v;
          b = y.pct ? y.v * (0.4 / 100) : y.v;
        }
        rgb = oklab(L, a, b);
        break;
      }
      default:
        return null;
    }
    // Numbers so far out of range that the conversion gives none read as
    // nothing.
    if (rgb.some(Number.isNaN)) return null;
    return { r: unit(rgb[0]), g: unit(rgb[1]), b: unit(rgb[2]), a: unit(got.alpha) };
  };

  globalThis.MixMusicColors = { parse };
})();
