import { beta, downloads, expect, load, nightly, test } from "./page.js";

// The page of the test builds: the nightly (#1462) and the newest beta
// (#1281). It reads GitHub's releases, which `seen` answers: each test asks
// for it, so that none reaches the live api.github.com.
const card = (page, kind) => page.locator(`[data-build="${kind}"]`);
// The files a card lists under a system, and a click on the system's name.
const system = (page, kind, id) => card(page, kind).locator(`[data-system="${id}"]`);
const files = (page, kind, id) => system(page, kind, id).locator("a").evaluateAll((as) => as.map((a) => a.textContent.split(":")[0]));
// Opens a system's downloads, which the visitor's own are already.
const unfold = async (page, kind, id) => {
  if (!(await system(page, kind, id).evaluate((d) => d.open))) await system(page, kind, id).locator("summary").click();
};
const abis = ["arm64-v8a", "armeabi-v7a", "x86_64", "Universal"];

test.describe("beta builds", () => {
  test("shows the newest beta, its files and checksums", async ({ page, seen }) => {
    await load(page, "/beta/");
    const b = card(page, "beta");
    await expect(b.getByText("Built from main, commit abcdef0.")).toBeVisible();
    // Its date, the release's, as its files have none.
    await expect(b.locator("[data-beta-date]")).toHaveText(", December 12, 2026");
    await expect(b.getByText("fix: the story card shows its title (#1280)")).toBeVisible();
    expect(await files(page, "beta", "android")).toEqual(abis);
    await unfold(page, "beta", "android");
    await expect(b.getByText(`SHA-256 ${"a".repeat(64)}`)).toBeVisible();
    expect(seen.console, "console errors").toEqual([]);
  });

  test("shows the nightly above the beta, at links that never change", async ({ page, seen }) => {
    await load(page, "/beta/");
    const n = card(page, "nightly");
    await expect(n.getByText("Nightly 2026-12-22 1234567")).toBeVisible();
    // Its newest file's date, not the first nightly's.
    await expect(n.locator("[data-beta-date]")).toHaveText(", December 22, 2026");
    await expect(n.getByText("Built from main, commit 1234567.")).toBeVisible();
    await expect(n.getByText("feat: a nightly of main every day (#1462)")).toBeVisible();
    expect(await files(page, "nightly", "android")).toEqual(abis);
    await unfold(page, "nightly", "android");
    await expect(system(page, "nightly", "android").locator("a").first()).toHaveAttribute(
      "href",
      "https://github.com/fzn0x/mixmusic/releases/download/nightly/mixmusic-nightly-android-arm64-v8a.apk",
    );
    await expect(n.getByText(`SHA-256 ${"b".repeat(64)}`)).toBeVisible();
    const order = await page.locator("[data-build]").evaluateAll((cards) => cards.map((c) => c.dataset.build));
    expect(order).toEqual(["nightly", "beta"]);
    await expect(page.locator("[data-beta-fallback]")).toBeHidden();
  });

  test("offers the nightly, not the beta, to Obtainium", async ({ page, seen }) => {
    await load(page, "/beta/");
    const badge = card(page, "nightly").getByRole("link", { name: "Get it on Obtainium" });
    await expect(badge).toBeVisible();
    await expect(card(page, "beta").getByAltText("Get it on Obtainium")).toHaveCount(0);
    // The page the badge opens hands Obtainium the app after r=. What the
    // app holds is tools/obtainium's to check.
    const link = new URL(await badge.getAttribute("href")).searchParams.get("r");
    const app = JSON.parse(link.replace("obtainium://app/", ""));
    expect(JSON.parse(app.additionalSettings).filterReleaseTitlesByRegEx).toBe("^Nightly");
    expect(seen.console, "console errors").toEqual([]);
  });

  test("says when there is no nightly yet", async ({ page, seen }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases/tags/nightly", (route) => route.fulfill({ status: 404, json: {} }));
    await load(page, "/beta/");
    await expect(card(page, "nightly").getByText("There is no nightly build right now.")).toBeVisible();
    await expect(card(page, "nightly").locator("[data-beta-files] a")).toHaveCount(0);
    await expect(card(page, "nightly").getByAltText("Get it on Obtainium")).toBeHidden();
    await expect(card(page, "beta").getByText("Built from main, commit abcdef0.")).toBeVisible();
  });

  test("skips releases that are no beta, and says so when there is none", async ({ page, seen }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases?**", (route) =>
      route.fulfill({ json: [{ ...beta, tag_name: "v1.0.0", prerelease: false }, { ...beta, tag_name: "beta-x", draft: true }] }),
    );
    await load(page, "/beta/");
    await expect(card(page, "beta").getByText("There is no beta right now.")).toBeVisible();
    await expect(card(page, "beta").locator("[data-beta-files] a")).toHaveCount(0);
  });

  // As GitHub listed two betas of December 23, 2026: the older one first.
  test("shows the beta published last, wherever GitHub lists it", async ({ page, seen }) => {
    const older = { ...beta, tag_name: "beta-20261223-d26165b", published_at: "2026-12-23T06:39:44Z", body: beta.body.replaceAll("abcdef0", "d26165b") };
    const newer = { ...beta, tag_name: "beta-20261223-5ee6b96", published_at: "2026-12-23T19:06:35Z", body: beta.body.replaceAll("abcdef0", "5ee6b96") };
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases?**", (route) => route.fulfill({ json: [older, newer, beta] }));
    await load(page, "/beta/");
    await expect(card(page, "beta").getByText("Built from main, commit 5ee6b96.")).toBeVisible();
    await expect(card(page, "beta").locator("[data-beta-date]")).toHaveText(", December 23, 2026");
  });

  test("keeps the link to GitHub when it limits the requests", async ({ page, seen }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases?**", (route) => route.fulfill({ status: 403, json: {} }));
    await load(page, "/beta/");
    await expect(card(page, "beta").getByText("GitHub limits how often it answers")).toBeVisible();
    // The nightly still shows, and the link stays for the beta.
    await expect(card(page, "nightly").getByText("Built from main, commit 1234567.")).toBeVisible();
    await expect(page.getByRole("link", { name: "the nightly and the betas are listed there" })).toBeVisible();
  });

  test("lists the downloads by system", async ({ page, seen }) => {
    await load(page, "/beta/");
    for (const kind of ["nightly", "beta"]) {
      const names = await card(page, kind).locator("summary").allTextContents();
      expect(names).toEqual(["Windows", "macOS", "Linux", "Android", "iPhone and iPad"]);
      expect(await files(page, kind, "windows")).toEqual(["Installer", "Installer for Arm", "Portable", "Portable for Arm"]);
      expect(await files(page, kind, "mac")).toEqual(["Disk image"]);
      expect(await files(page, kind, "linux")).toEqual([".deb", ".rpm", "AppImage", "Archive", ".deb for Arm64", ".rpm for Arm64", "AppImage for Arm64", "Archive for Arm64"]);
      expect(await files(page, kind, "ios")).toEqual(["IPA"]);
      // Every download of the build has its link.
      await expect(card(page, kind).locator("[data-beta-files] a")).toHaveCount(downloads.length);
    }
    await unfold(page, "nightly", "linux");
    const deb = system(page, "nightly", "linux").getByRole("link", { name: ".deb: Debian 13, Ubuntu 24.04 and later" });
    await expect(deb).toBeVisible();
    await expect(deb).toHaveAttribute("href", "https://github.com/fzn0x/mixmusic/releases/download/nightly/mixmusic-nightly-linux-gtk4-amd64.deb");
    expect(seen.console, "console errors").toEqual([]);
  });

  // The browsers of the checks run on more than one system, so the page is
  // told which one it is on.
  for (const [name, userAgent, platform, maxTouchPoints, id] of [
    ["Windows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", "Win32", 10, "windows"],
    ["macOS", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", "MacIntel", 0, "mac"],
    ["Linux", "Mozilla/5.0 (X11; Linux x86_64)", "Linux x86_64", 0, "linux"],
    ["Android", "Mozilla/5.0 (Linux; Android 15; Pixel 9)", "Linux aarch64", 5, "android"],
    ["an iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)", "iPhone", 5, "ios"],
    ["an iPad", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", "MacIntel", 5, "ios"],
  ]) {
    test(`opens the visitor's own downloads on ${name}`, async ({ page, seen }) => {
      await page.addInitScript(
        ([ua, p, touch]) => {
          for (const [k, v] of Object.entries({ userAgent: ua, platform: p, maxTouchPoints: touch, userAgentData: undefined })) {
            Object.defineProperty(Navigator.prototype, k, { get: () => v, configurable: true });
          }
        },
        [userAgent, platform, maxTouchPoints],
      );
      await load(page, "/beta/");
      for (const kind of ["nightly", "beta"]) {
        await expect(card(page, kind).locator("details")).toHaveCount(5);
        const open = await card(page, kind).locator("details[open]").evaluateAll((ds) => ds.map((d) => d.dataset.system));
        expect(open).toEqual([id]);
      }
    });
  }

  test("shows a build that holds the APKs alone", async ({ page, seen }) => {
    const apks = { ...nightly, assets: nightly.assets.filter((a) => a.name.endsWith(".apk")) };
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases/tags/nightly", (route) => route.fulfill({ json: apks }));
    await load(page, "/beta/");
    await expect(card(page, "nightly").locator("summary")).toHaveText(["Android"]);
    await expect(system(page, "nightly", "android").locator("a").first()).toBeVisible();
  });

  test.describe("east of UTC", () => {
    // Where it's past midnight when a scheduled nightly publishes.
    test.use({ timezoneId: "Asia/Jakarta" });

    test("dates the nightly by its newest file, in UTC as its title is", async ({ page, seen }) => {
      await load(page, "/beta/");
      await expect(card(page, "nightly").locator("[data-beta-date]")).toHaveText(", December 22, 2026");
    });
  });

  test("leaves out the files of a nightly that stopped halfway", async ({ page, seen }) => {
    const left = {
      name: "new-mixmusic-nightly-android-arm64-v8a.apk",
      updated_at: "2026-12-23T20:03:00Z",
      browser_download_url: "https://github.com/fzn0x/mixmusic/releases/download/nightly/new-mixmusic-nightly-android-arm64-v8a.apk",
    };
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases/tags/nightly", (route) =>
      route.fulfill({ json: { ...nightly, assets: [left, ...nightly.assets] } }),
    );
    await load(page, "/beta/");
    const n = card(page, "nightly");
    await expect(n.locator("[data-beta-date]")).toHaveText(", December 22, 2026");
    await expect(system(page, "nightly", "android").locator("a").first()).toHaveAttribute(
      "href",
      "https://github.com/fzn0x/mixmusic/releases/download/nightly/mixmusic-nightly-android-arm64-v8a.apk",
    );
  });
});
