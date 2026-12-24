// The page of the test builds (/beta, templates/beta.html): the nightly,
// the pre-release tagged nightly that .github/workflows/nightly.yml
// publishes from main every day it changes (#1462), and the newest
// pre-release tagged beta-*, which .github/workflows/beta.yml publishes.
// Both are read from GitHub's API as stars.js reads the star count: two
// requests when the page opens, nothing kept in the browser, nothing sent
// elsewhere. When GitHub doesn't answer, or limits the visitor's address,
// each card says so and the page keeps its link to the releases on GitHub.
(() => {
  const REPO = "fzn0x/mixmusic";
  const API = `https://api.github.com/repos/${REPO}`;
  const DOWNLOADS = `https://github.com/${REPO}/releases/`;
  const nightly = document.querySelector('[data-build="nightly"]');
  const beta = document.querySelector('[data-build="beta"]');
  if (!nightly && !beta) return;
  // The link to the releases on GitHub stays while either card failed.
  const fallback = document.querySelector("[data-beta-fallback]");
  let failures = 0;

  const say = (card, text) => {
    const status = card.querySelector("[data-beta-status]");
    status.textContent = text;
    status.hidden = false;
  };

  // The systems and their files, as the builds name them (desktop-apps.yml,
  // android-apks.yml, ios-ipa.yml), in the order shown: what most people need first.
  const systems = [
    {
      id: "windows",
      name: "Windows",
      files: [
        { suffix: "-windows-amd64-setup.exe", name: "Installer", help: "Most PCs, with an Intel or AMD chip" },
        { suffix: "-windows-arm64-setup.exe", name: "Installer for Arm", help: "PCs with a Snapdragon chip" },
        { suffix: "-windows-amd64-portable.zip", name: "Portable", help: "Runs without installing" },
        { suffix: "-windows-arm64-portable.zip", name: "Portable for Arm", help: "Runs without installing" },
      ],
    },
    {
      id: "mac",
      name: "macOS",
      files: [{ suffix: "-macos13-universal.dmg", name: "Disk image", help: "macOS 13 and later, Apple silicon and Intel" }],
    },
    {
      id: "linux",
      name: "Linux",
      files: [
        { suffix: "-linux-gtk4-amd64.deb", name: ".deb", help: "Debian 13, Ubuntu 24.04 and later" },
        { suffix: "-linux-gtk4-amd64.rpm", name: ".rpm", help: "Fedora 40, openSUSE and later" },
        { suffix: "-linux-gtk4-amd64.AppImage", name: "AppImage", help: "Any with GTK 4.14 and WebKitGTK 6.0" },
        { suffix: "-linux-gtk4-amd64.tar.gz", name: "Archive", help: "Unpack it and run mixmusic" },
        { suffix: "-linux-gtk4-arm64.deb", name: ".deb for Arm64", help: "Debian 13, Ubuntu 24.04 and later" },
        { suffix: "-linux-gtk4-arm64.rpm", name: ".rpm for Arm64", help: "Fedora 40, openSUSE and later" },
        { suffix: "-linux-gtk4-arm64.AppImage", name: "AppImage for Arm64", help: "Any with GTK 4.14 and WebKitGTK 6.0" },
        { suffix: "-linux-gtk4-arm64.tar.gz", name: "Archive for Arm64", help: "Unpack it and run mixmusic" },
      ],
    },
    {
      id: "android",
      name: "Android",
      files: [
        { suffix: "-android-arm64-v8a.apk", name: "arm64-v8a", help: "Most phones and tablets" },
        { suffix: "-android-armeabi-v7a.apk", name: "armeabi-v7a", help: "Older 32-bit phones and tablets" },
        { suffix: "-android-x86_64.apk", name: "x86_64", help: "Emulators and Chromebooks" },
        { suffix: "-android.apk", name: "Universal", help: "Every chip, a larger download" },
      ],
    },
    {
      id: "ios",
      name: "iPhone and iPad",
      files: [{ suffix: "-ios.ipa", name: "IPA", help: "iOS and iPadOS 17 and later, to install with AltStore Classic, SideStore or Sideloadly" }],
    },
  ];

  // The visitor's system, whose downloads show open; "" for one that the
  // browser doesn't tell. Android first, as it names itself Linux too. An iPad names itself a Mac, which has no
  // touch screen.
  const ua = navigator.userAgent;
  const platform = navigator.userAgentData?.platform || navigator.platform || ua;
  const yours = /Android/.test(ua)
    ? "android"
    : /iPhone|iPad/.test(ua) || (/Mac/.test(platform) && navigator.maxTouchPoints > 1)
      ? "ios"
      : /Mac/.test(platform)
        ? "mac"
        : /Win/.test(platform)
          ? "windows"
          : /Linux|X11/.test(platform)
            ? "linux"
            : "";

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

  // show fills card with the build rel: its name, date, ref, what it holds
  // and its downloads, from the notes beta-notes.sh writes.
  const show = (card, rel) => {
    const body = typeof rel.body === "string" ? rel.body : "";
    card.querySelector("[data-beta-name]").textContent = rel.name || rel.tag_name;
    // Its files, but the new-* copies a nightly uploads beside its old files
    // before they take their place: a run that stopped halfway leaves some.
    const assets = (Array.isArray(rel.assets) ? rel.assets : []).filter(
      (a) => a && typeof a.name === "string" && !a.name.startsWith("new-"),
    );
    // A build's date is its newest file's: the nightly keeps one release
    // and replaces its files each night, so the release's own date stays
    // the first nightly's. In UTC, as the builds' titles and tags date them.
    const uploaded = assets.map((a) => Date.parse(a.updated_at)).filter((t) => !Number.isNaN(t));
    const date = new Date(uploaded.length ? Math.max(...uploaded) : rel.published_at || rel.created_at);
    if (!Number.isNaN(date.getTime())) {
      const el = card.querySelector("[data-beta-date]");
      el.textContent = `, ${date.toLocaleDateString("en", { year: "numeric", month: "long", day: "numeric", timeZone: "UTC" })}`;
    }
    const ref = /^Ref: `?([^`\n]+)`?\s*$/m.exec(body);
    const commit = /^Commit: \[`?([0-9a-f]{7,40})`?\]/m.exec(body);
    card.querySelector("[data-beta-ref]").textContent = ref ? `Built from ${ref[1]}${commit ? `, commit ${commit[1]}` : ""}.` : "";

    const holds = card.querySelector("[data-beta-holds]");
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
      li.textContent = `and ${items.length - 12} more, on the build's page`;
      holds.append(li);
    }
    if (!items.length) holds.parentElement.querySelectorAll("h3")[0].hidden = true;

    // Each system's downloads fold under its name, but the visitor's own; a
    // build that holds one system's alone, as those before #1526, shows them.
    const groups = card.querySelector("[data-beta-files]");
    const checks = sums(body);
    for (const system of systems) {
      const list = document.createElement("ul");
      list.className = "beta-files";
      for (const f of system.files) {
        const asset = assets.find((a) => a.name.endsWith(f.suffix));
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
      if (!list.children.length) continue;
      const group = document.createElement("details");
      group.className = "beta-system";
      group.dataset.system = system.id;
      group.open = system.id === yours;
      const name = document.createElement("summary");
      name.textContent = system.name;
      group.append(name, list);
      groups.append(group);
    }
    if (groups.children.length === 1) groups.firstElementChild.open = true;
    const page = card.querySelector("[data-beta-page]");
    if (own(rel.html_url, DOWNLOADS)) page.href = rel.html_url;
    card.querySelector("[data-beta-status]").hidden = true;
    card.querySelector("[data-beta-result]").hidden = false;
    if (fallback && !failures) fallback.hidden = true;
  };

  // get reads a GitHub address: null when there is nothing there.
  const get = (url) =>
    fetch(url, { headers: { Accept: "application/vnd.github+json" } }).then((res) => {
      if (res.status === 403 || res.status === 429) throw new Error("limit");
      if (res.status === 404) return null;
      return res.ok ? res.json() : Promise.reject(new Error(`GitHub answered ${res.status}`));
    });

  const failed = (card) => (err) => {
    say(card, err.message === "limit" ? "GitHub limits how often it answers this address. Try again in an hour, or open the releases on GitHub." : "GitHub didn't answer. Open the releases on GitHub instead.");
    failures++;
    if (fallback) fallback.hidden = false;
  };

  if (nightly) {
    get(`${API}/releases/tags/nightly`)
      .then((rel) => {
        // GitHub shows visitors no draft; this keeps one out should it.
        if (!rel || rel.tag_name !== "nightly" || !rel.prerelease || rel.draft) {
          return say(nightly, "There is no nightly build right now. When there is one, it shows here.");
        }
        show(nightly, rel);
      })
      .catch(failed(nightly));
  }

  if (beta) {
    get(`${API}/releases?per_page=30`)
      .then((releases) => {
        // The one published last: the API's own order isn't by date, and it
        // has listed an older beta above a newer one. Drafts aren't shown to
        // visitors.
        const betas = (Array.isArray(releases) ? releases : []).filter((r) => r && r.prerelease && !r.draft && typeof r.tag_name === "string" && r.tag_name.startsWith("beta-"));
        const at = (r) => Date.parse(r.published_at) || 0;
        const rel = betas.sort((a, b) => at(b) - at(a))[0];
        if (!rel) return say(beta, "There is no beta right now. When there is one, it shows here.");
        show(beta, rel);
      })
      .catch(failed(beta));
  }
})();
