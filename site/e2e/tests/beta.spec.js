import { beta, expect, load, nightly, test } from "./page.js";

// The page of the test builds: the nightly (#1462) and the newest beta
// (#1281). It reads GitHub's releases, which `seen` answers: each test asks
// for it, so that none reaches the live api.github.com.
const card = (page, kind) => page.locator(`[data-build="${kind}"]`);
const files = (page, kind) => card(page, kind).locator("[data-beta-files] a").evaluateAll((as) => as.map((a) => a.textContent.split(":")[0]));

test.describe("beta builds", () => {
  test("shows the newest beta, its files and checksums", async ({ page, seen }) => {
    await load(page, "/beta/");
    const b = card(page, "beta");
    await expect(b.getByText("Built from main, commit abcdef0.")).toBeVisible();
    // Its date, the release's, as its files have none.
    await expect(b.locator("[data-beta-date]")).toHaveText(", December 12, 2026");
    await expect(b.getByText("fix: the story card shows its title (#1280)")).toBeVisible();
    expect(await files(page, "beta")).toEqual(["arm64-v8a", "armeabi-v7a", "x86_64", "Universal"]);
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
    expect(await files(page, "nightly")).toEqual(["arm64-v8a", "armeabi-v7a", "x86_64", "Universal"]);
    await expect(n.locator("[data-beta-files] a").first()).toHaveAttribute(
      "href",
      "https://github.com/fzn0x/mixmusic/releases/download/nightly/mixmusic-nightly-android-arm64-v8a.apk",
    );
    await expect(n.getByText(`SHA-256 ${"b".repeat(64)}`)).toBeVisible();
    const order = await page.locator("[data-build]").evaluateAll((cards) => cards.map((c) => c.dataset.build));
    expect(order).toEqual(["nightly", "beta"]);
    await expect(page.locator("[data-beta-fallback]")).toBeHidden();
  });

  test("says when there is no nightly yet", async ({ page, seen }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases/tags/nightly", (route) => route.fulfill({ status: 404, json: {} }));
    await load(page, "/beta/");
    await expect(card(page, "nightly").getByText("There is no nightly build right now.")).toBeVisible();
    await expect(card(page, "nightly").locator("[data-beta-files] a")).toHaveCount(0);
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

  test("keeps the link to GitHub when it limits the requests", async ({ page, seen }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases?**", (route) => route.fulfill({ status: 403, json: {} }));
    await load(page, "/beta/");
    await expect(card(page, "beta").getByText("GitHub limits how often it answers")).toBeVisible();
    // The nightly still shows, and the link stays for the beta.
    await expect(card(page, "nightly").getByText("Built from main, commit 1234567.")).toBeVisible();
    await expect(page.getByRole("link", { name: "the nightly and the betas are listed there" })).toBeVisible();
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
    await expect(n.locator("[data-beta-files] a").first()).toHaveAttribute(
      "href",
      "https://github.com/fzn0x/mixmusic/releases/download/nightly/mixmusic-nightly-android-arm64-v8a.apk",
    );
  });
});
