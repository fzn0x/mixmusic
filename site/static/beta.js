// The page of the newest beta (/beta, templates/beta.html): the newest
// pre-release of MixMusic tagged beta-*, which .github/workflows/beta.yml
// publishes, read from GitHub's API as stars.js reads the star count: one
// request when the page opens, nothing kept in the browser, nothing sent
// elsewhere. When GitHub doesn't answer, or limits the visitor's address,
// the page says so and keeps its link to the releases on GitHub.
(() => {
  const root = document.querySelector("[data-beta]");
  if (!root) return;
  const REPO = "fzn0x/mixmusic";
  const DOWNLOADS = `https://github.com/${REPO}/releases/`;
  const status = root.querySelector("[data-beta-status]");
  const result = root.querySelector("[data-beta-result]");
  const say = (text) => {
    status.textContent = text;
    status.hidden = false;
  };

  // The ABIs, as the beta's APKs name them, in the order shown: the arm64
  // phones most people have first.
  const files = [
    { suffix: "-android-arm64-v8a.apk", name: "arm64-v8a", help: "Most phones and tablets" },
    { suffix: "-android-armeabi-v7a.apk", name: "armeabi-v7a", help: "Older 32-bit phones and tablets" },
    { suffix: "-android-x86_64.apk", name: "x86_64", help: "Emulators and Chromebooks" },
    { suffix: "-android.apk", name: "Universal", help: "Every chip, a larger download" },
  ];

  // A link only to the repository's own release downloads and pages.
  const own = (url, prefix) => typeof url === "string" && url.startsWith(prefix);

  // The checksums the notes list, "<64 hex> *<file name>" or with two spaces.
  const sums = (body) => {
    const out = {};
    for (const line of body.split(/\r?\n/)) {
      const m = /^\s*([0-9a-f]{64}) [ *](\S+)\s*$/.exec(line);
      if (m) out[m[2]] = m[1];
    }
    return out;
  };

  const show = (rel) => {
    const body = typeof rel.body === "string" ? rel.body : "";
    root.querySelector("[data-beta-name]").textContent = rel.name || rel.tag_name;
    const date = new Date(rel.published_at || rel.created_at);
    if (!Number.isNaN(date.getTime())) {
      const el = root.querySelector("[data-beta-date]");
      el.textContent = `, ${date.toLocaleDateString("en", { year: "numeric", month: "long", day: "numeric" })}`;
    }
    const ref = /^Ref: `?([^`\n]+)`?\s*$/m.exec(body);
    const commit = /^Commit: \[`?([0-9a-f]{7,40})`?\]/m.exec(body);
    root.querySelector("[data-beta-ref]").textContent = ref ? `Built from ${ref[1]}${commit ? `, commit ${commit[1]}` : ""}.` : "";

    const holds = root.querySelector("[data-beta-holds]");
    const items = [];
    let inHolds = false;
    for (const line of body.split(/\r?\n/)) {
      if (/^#+\s/.test(line)) inHolds = /^#+\s+What it holds/i.test(line);
      else if (inHolds && line.startsWith("- ")) items.push(line.slice(2));
    }
    for (const text of items.slice(0, 12)) {
      const li = document.createElement("li");
      li.textContent = text;
      holds.append(li);
    }
    if (items.length > 12) {
      const li = document.createElement("li");
      li.textContent = `and ${items.length - 12} more, on the beta's page`;
      holds.append(li);
    }
    if (!items.length) holds.parentElement.querySelectorAll("h3")[0].hidden = true;

    const list = root.querySelector("[data-beta-files]");
    const checks = sums(body);
    for (const f of files) {
      const asset = (rel.assets || []).find((a) => typeof a.name === "string" && a.name.endsWith(f.suffix));
      if (!asset || !own(asset.browser_download_url, DOWNLOADS)) continue;
      const li = document.createElement("li");
      const a = document.createElement("a");
      a.className = `btn ${list.children.length ? "btn-tonal" : "btn-filled"}`;
      a.href = asset.browser_download_url;
      a.textContent = `${f.name}: ${f.help}`;
      li.append(a);
      const sum = checks[asset.name] || (typeof asset.digest === "string" && asset.digest.startsWith("sha256:") ? asset.digest.slice(7) : "");
      if (sum) {
        const code = document.createElement("code");
        code.className = "beta-sum";
        code.textContent = `SHA-256 ${sum}`;
        li.append(code);
      }
      list.append(li);
    }
    const page = root.querySelector("[data-beta-page]");
    if (own(rel.html_url, DOWNLOADS)) page.href = rel.html_url;
    status.hidden = true;
    result.hidden = false;
    document.querySelector("[data-beta-fallback]")?.setAttribute("hidden", "");
  };

  fetch(`https://api.github.com/repos/${REPO}/releases?per_page=30`, { headers: { Accept: "application/vnd.github+json" } })
    .then((res) => {
      if (res.status === 403 || res.status === 429) throw new Error("limit");
      return res.ok ? res.json() : Promise.reject(new Error(`GitHub answered ${res.status}`));
    })
    .then((releases) => {
      // The API lists the newest first; drafts aren't shown to visitors.
      const beta = (Array.isArray(releases) ? releases : []).find((r) => r && r.prerelease && !r.draft && typeof r.tag_name === "string" && r.tag_name.startsWith("beta-"));
      if (!beta) return say("There is no beta right now. When there is one, it shows here.");
      show(beta);
    })
    .catch((err) => {
      say(err.message === "limit" ? "GitHub limits how often it answers this address. Try again in an hour, or open the betas on GitHub." : "GitHub didn't answer. Open the betas on GitHub instead.");
      const link = document.querySelector("[data-beta-fallback]");
      if (link) link.hidden = false;
    });
})();
