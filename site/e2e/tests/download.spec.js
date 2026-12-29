// The download cards of the home page (#1841): each system's button takes its
// file itself, of the page's release until GitHub tells of a newer one, and
// the buttons at the top and the end take the visitor's.
import { readFileSync } from "node:fs";
import { expect, load, test } from "./page.js";

const RELEASES = "https://github.com/fzn0x/mixmusic/releases/download/";

// The files a release has, as its notes list them.
const notes = readFileSync(new URL("../../../.github/release-notes.md", import.meta.url), "utf8");
const released = new Set([...notes.matchAll(/\/mixmusic-\{version\}([^)\s]+)\)/g)].map((m) => m[1]));

const mains = {
  mac: "-macos13-universal.dmg",
  windows: "-windows-amd64-setup.exe",
  linux: "-linux-gtk4-amd64.deb",
  android: "-android.apk",
};

const phone = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36";
const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1";

const main = (page, os) => page.locator(`.system[data-os="${os}"] .btn`);
const files = (page) => page.locator("a[data-file]").evaluateAll((links) => links.map((a) => a.href));

// on has the page take the visitor's system for the one of platform, which
// the browser tells beside its user agent.
const on = (page, platform) =>
  page.addInitScript((value) => {
    Object.defineProperty(navigator, "userAgentData", { get: () => undefined });
    Object.defineProperty(navigator, "platform", { get: () => value });
  }, platform);

// newer has GitHub tell of a release 9.9.9 with the files of suffixes.
const newer = (page, suffixes, from = `${RELEASES}v9.9.9/`) =>
  page.route("https://api.github.com/repos/fzn0x/mixmusic/releases/latest", (route) =>
    route.fulfill({
      json: { tag_name: "v9.9.9", assets: suffixes.map((s) => ({ name: `mixmusic-9.9.9${s}`, browser_download_url: `${from}mixmusic-9.9.9${s}` })) },
    }),
  );

test("each system's button takes a file that a release has", async ({ page, seen }) => {
  await load(page, "/");
  const start = `${RELEASES}v`;
  const all = await files(page);
  expect(all.length).toBeGreaterThan(Object.keys(mains).length);
  for (const href of all) {
    expect(href.startsWith(start), href).toBe(true);
    const suffix = href.slice(href.lastIndexOf("/mixmusic-") + "/mixmusic-".length).replace(/^\d+\.\d+\.\d+/, "");
    expect(released, `${href}, in the release's notes`).toContain(suffix);
  }
  for (const [os, suffix] of Object.entries(mains)) {
    expect((await main(page, os).getAttribute("href")).endsWith(suffix), os).toBe(true);
  }
  expect(seen.console).toEqual([]);
});

test("the files are the newest release's once GitHub tells of it", async ({ page, seen }) => {
  await newer(page, [mains.mac, mains.windows, mains.linux, "-android-tv.apk"]);
  await load(page, "/");
  await expect(page.locator("[data-version]").first()).toContainText("9.9.9");
  await expect(main(page, "windows")).toHaveAttribute("href", `${RELEASES}v9.9.9/mixmusic-9.9.9${mains.windows}`);
  // One that release lacks stays the page's, which is there.
  await expect(main(page, "android")).not.toHaveAttribute("href", /9\.9\.9/);
  expect(seen.console).toEqual([]);
});

test("a file from elsewhere isn't linked", async ({ page, seen }) => {
  await newer(page, Object.values(mains), "https://example.com/");
  await load(page, "/");
  await expect(page.locator("[data-version]").first()).toContainText("9.9.9");
  for (const href of await files(page)) expect(href.startsWith(RELEASES), href).toBe(true);
  expect(seen.console).toEqual([]);
});

test("the chips' names are out of the way until asked for", async ({ page, seen }) => {
  await load(page, "/");
  const chip = page.getByRole("link", { name: "arm64-v8a" });
  await expect(chip).toBeHidden();
  await page.getByText("Smaller files, if you know your chip").click();
  await expect(chip).toBeVisible();
  expect(seen.console).toEqual([]);
});

test.describe("on an Android phone", () => {
  test.use({ userAgent: phone });
  test("the buttons at the top and the end take the APK of every phone", async ({ page, seen }) => {
    await on(page, "Linux armv81");
    await newer(page, [mains.android]);
    await load(page, "/");
    const buttons = page.locator("[data-download]");
    await expect(buttons).toHaveCount(2);
    for (const button of await buttons.all()) {
      await expect(button).toHaveAttribute("href", `${RELEASES}v9.9.9/mixmusic-9.9.9${mains.android}`);
      await expect(button).toHaveText(/Download for Android/);
    }
    expect(seen.console).toEqual([]);
  });
});

test("on Linux, whose file depends on the distribution, they lead to the cards", async ({ page, seen }) => {
  await on(page, "Linux x86_64");
  await load(page, "/");
  for (const button of await page.locator("[data-download]").all()) {
    await expect(button).toHaveText(/Download for Linux/);
    await expect(button).toHaveAttribute("href", "#download");
  }
  expect(seen.console).toEqual([]);
});

test.describe("on an iPhone", () => {
  test.use({ userAgent: iphone });
  test("the buttons at the top and the end lead to the cards", async ({ page, seen }) => {
    await on(page, "iPhone");
    await load(page, "/");
    for (const button of await page.locator("[data-download]").all()) await expect(button).toHaveAttribute("href", "#download");
    expect(seen.console).toEqual([]);
  });
});
