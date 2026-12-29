// The download cards of the home page (#1841): each system's button takes its
// file itself, of the page's release until GitHub tells of a newer one, and
// the buttons at the top and the end take the visitor's.
import { expect, load, test } from "./page.js";

const RELEASES = "https://github.com/fzn0x/mixmusic/releases/download/";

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
const on = (page, platform, touch = 0) =>
  page.addInitScript(
    ([value, points]) => {
      Object.defineProperty(navigator, "userAgentData", { get: () => undefined });
      Object.defineProperty(navigator, "platform", { get: () => value });
      Object.defineProperty(navigator, "maxTouchPoints", { get: () => points });
    },
    [platform, touch],
  );

// newer has GitHub tell of a release 9.9.9 with the files of suffixes.
const newer = (page, suffixes, from = `${RELEASES}v9.9.9/`) =>
  page.route("https://api.github.com/repos/fzn0x/mixmusic/releases/latest", (route) =>
    route.fulfill({
      json: { tag_name: "v9.9.9", assets: suffixes.map((s) => ({ name: `mixmusic-9.9.9${s}`, browser_download_url: `${from}mixmusic-9.9.9${s}` })) },
    }),
  );

// The names of the files are those of a release: tools/sitefinish's
// TestDownloads compares them with its notes.
test("each system's button takes its file", async ({ page, seen }) => {
  await load(page, "/");
  for (const [os, suffix] of Object.entries(mains)) {
    const href = await main(page, os).getAttribute("href");
    expect(href, os).toMatch(/^https:\/\/github\.com\/fzn0x\/mixmusic\/releases\/download\/v([\d.]+)\/mixmusic-\1-/);
    expect(href.endsWith(suffix), href).toBe(true);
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
      // Its words change once it has been in the window (morph.js), which the
      // scroll through the page as it loads can go past too fast for.
      await button.scrollIntoViewIfNeeded();
      await expect(button).toHaveText(/Download for Android/);
    }
    expect(seen.console).toEqual([]);
  });
});

// Where the file isn't one, or isn't one to take, they lead to the cards. An
// iPad names itself a Mac, and a TV an Android device, as a tablet does.
for (const [name, userAgent, platform, touch] of [
  ["Linux", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Linux x86_64", 0],
  ["an iPhone", iphone, "iPhone", 5],
  ["an iPad", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15", "MacIntel", 5],
  ["a TV", "Mozilla/5.0 (Linux; Android 12; BRAVIA 4K VH2) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Linux armv8l", 0],
]) {
  test.describe(`on ${name}`, () => {
    test.use({ userAgent });
    test("the buttons at the top and the end lead to the cards", async ({ page, seen }) => {
      await on(page, platform, touch);
      await load(page, "/");
      const buttons = page.locator("[data-download]");
      await expect(buttons).toHaveCount(2);
      for (const button of await buttons.all()) await expect(button).toHaveAttribute("href", "#download");
      expect(seen.console).toEqual([]);
    });
  });
}

test.describe("on a Mac", () => {
  test.use({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15" });
  test("the buttons at the top and the end take the .dmg", async ({ page, seen }) => {
    await on(page, "MacIntel");
    await load(page, "/");
    for (const button of await page.locator("[data-download]").all()) await expect(button).toHaveAttribute("href", /-macos13-universal\.dmg$/);
    expect(seen.console).toEqual([]);
  });
});
