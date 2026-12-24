import { expect, test as base } from "@playwright/test";

// The one outside address the site asks for, the star count, the latest
// release, the releases and the nightly (the beta page's) on GitHub, is
// answered here, so that no check calls a live service.
//
// What a test build holds, after its name and version: the APKs, the
// IPA for iPhone and iPad (#1463), and the computers' downloads (#1526).
export const downloads = [
  "-android.apk",
  "-android-arm64-v8a.apk",
  "-android-armeabi-v7a.apk",
  "-android-x86_64.apk",
  "-ios.ipa",
  "-linux-gtk4-amd64.AppImage",
  "-linux-gtk4-amd64.deb",
  "-linux-gtk4-amd64.rpm",
  "-linux-gtk4-amd64.tar.gz",
  "-linux-gtk4-arm64.AppImage",
  "-linux-gtk4-arm64.deb",
  "-linux-gtk4-arm64.rpm",
  "-linux-gtk4-arm64.tar.gz",
  "-macos13-universal.dmg",
  "-windows-amd64-portable.zip",
  "-windows-amd64-setup.exe",
  "-windows-arm64-portable.zip",
  "-windows-arm64-setup.exe",
];

export const beta = {
  tag_name: "beta-20261212-abcdef0",
  name: "Beta beta-20261212-abcdef0",
  prerelease: true,
  draft: false,
  published_at: "2026-12-12T10:00:00Z",
  html_url: "https://github.com/fzn0x/mixmusic/releases/tag/beta-20261212-abcdef0",
  body: [
    "**A test build, not a release.**",
    "",
    "Ref: `main`",
    "Commit: [`abcdef0`](https://github.com/fzn0x/mixmusic/commit/abcdef0123456789abcdef0123456789abcdef01)",
    "",
    "### What it holds",
    "",
    "- fix: the story card shows its title (#1280)",
    "- feat: A-B loop (#1214)",
    "",
    "### Checksums",
    "",
    "SHA-256:",
    "",
    `    ${"a".repeat(64)} *mixmusic-0.5.15-beta.202612121000-android-arm64-v8a.apk`,
  ].join("\n"),
  assets: downloads.map((file) => ({
    name: `mixmusic-0.5.15-beta.202612121000${file}`,
    browser_download_url: `https://github.com/fzn0x/mixmusic/releases/download/beta-20261212-abcdef0/mixmusic-0.5.15-beta.202612121000${file}`,
  })),
};

// The nightly (nightly.yml), as GitHub's releases/tags/nightly answers it:
// published with the first nightly, its files replaced since.
export const nightly = {
  tag_name: "nightly",
  name: "Nightly 2026-12-22 1234567",
  prerelease: true,
  draft: false,
  published_at: "2026-12-01T19:45:00Z",
  html_url: "https://github.com/fzn0x/mixmusic/releases/tag/nightly",
  body: [
    "**A test build, not a release.**",
    "",
    "Ref: `main`",
    "Commit: [`1234567`](https://github.com/fzn0x/mixmusic/commit/1234567890abcdef1234567890abcdef12345678)",
    "",
    "### What it holds",
    "",
    "- feat: a nightly of main every day (#1462)",
    "",
    "### Checksums",
    "",
    "SHA-256:",
    "",
    `    ${"b".repeat(64)} *mixmusic-nightly-android-arm64-v8a.apk`,
  ].join("\n"),
  assets: downloads.map((file) => ({
    name: `mixmusic-nightly${file}`,
    // The newest file names the date, in UTC: the one of every chip went up
    // last, at the hour a scheduled nightly publishes.
    updated_at: file === "-android.apk" ? "2026-12-22T20:05:00Z" : "2026-12-21T20:00:00Z",
    browser_download_url: `https://github.com/fzn0x/mixmusic/releases/download/nightly/mixmusic-nightly${file}`,
  })),
};

const github = (route) => {
  const url = route.request().url();
  if (url.endsWith("/releases/tags/nightly")) return route.fulfill({ json: nightly });
  if (/\/releases\?/.test(url)) return route.fulfill({ json: [beta] });
  if (url.endsWith("/releases/latest")) {
    return route.fulfill({ json: { tag_name: "v0.0.0", html_url: "https://github.com/fzn0x/mixmusic/releases/tag/v0.0.0", assets: [] } });
  }
  return route.fulfill({ json: { stargazers_count: 1234 } });
};

// test is Playwright's, with `seen` added: what the page did wrong while it
// loaded, which a test reads after loading the page with `load`.
export const test = base.extend({
  seen: async ({ page, baseURL }, use) => {
    const seen = { console: [], failed: [], outside: [] };
    await page.route("https://api.github.com/**", github);
    page.on("console", (m) => {
      if (m.type() === "error") seen.console.push(`${m.text()} (${m.location().url})`);
    });
    page.on("pageerror", (e) => seen.console.push(`uncaught: ${e.message}`));
    page.on("requestfailed", (r) => {
      // A browser drops the video it began to fetch once it has what it
      // needs (Chromium says aborted, Firefox says parsed data cached),
      // which is not a failure. A video the server refuses still fails, in
      // the status check below.
      if (r.resourceType() === "media") return;
      seen.failed.push(`${r.method()} ${r.url()}: ${r.failure()?.errorText}`);
    });
    page.on("response", (r) => {
      if (r.status() >= 400) seen.failed.push(`${r.request().method()} ${r.url()}: ${r.status()}`);
    });
    page.on("request", (r) => {
      const url = new URL(r.url());
      if (!r.url().startsWith(baseURL) && !/^(data|blob|about):/.test(r.url()) && url.hostname !== "api.github.com") seen.outside.push(r.url());
    });
    await use(seen);
  },
});

// load opens a page and waits until it is quiet: loaded, its fonts ready,
// and every image fetched, which is scrolled through for the lazy ones. It
// ends back at the top.
export const load = async (page, path) => {
  const response = await page.goto(path, { waitUntil: "load" });
  expect(response.status(), `${path} answered`).toBe(200);
  await page.evaluate(() => document.fonts.ready);
  // Instant, not smooth as the site scrolls where motion is allowed
  // (docs.css, styles.css): a smooth scroll back up could still be on its
  // way, or stop short, when the checks look, and the top bar then covered
  // the page under it.
  await page.evaluate(async () => {
    const step = Math.max(200, innerHeight / 2);
    for (let y = 0; y < document.documentElement.scrollHeight; y += step) {
      scrollTo({ top: y, behavior: "instant" });
      await new Promise((r) => setTimeout(r, 40));
    }
    scrollTo({ top: 0, behavior: "instant" });
  });
  await expect.poll(() => page.evaluate(() => scrollY), { message: `${path} back at its top` }).toBe(0);
  await page.waitForLoadState("networkidle");
  // Whatever eases in has finished: what the page tells is running, then a
  // moment more for what it may not tell, as a transition of a heading's
  // "#" mark, a pseudo-element, in WebKit.
  await settle(page);
  await page.waitForTimeout(600);
};

// settle waits until the animations and transitions that end have ended:
// the hero's entrance and the reveals the scroll began, which take 640 ms
// after a delay of up to 320 ms, among them. One that loops never ends,
// and isn't waited for. A reveal can start a frame after the scroll, so it
// looks again until none runs. A fixed wait of 600 ms alone let WebKit's
// check of contrast see the tour's tabs half faded in.
export const settle = async (page) => {
  await page.evaluate(async () => {
    const frames = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
    for (let i = 0; i < 10; i++) {
      await frames();
      const ending = document.getAnimations().filter((a) => a.playState === "running" && a.effect?.getComputedTiming().endTime !== Infinity);
      if (!ending.length) return;
      await Promise.all(ending.map((a) => a.finished.catch(() => {})));
    }
  });
};

export { expect };
