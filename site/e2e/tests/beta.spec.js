import { beta, expect, load, test } from "./page.js";

// The page of the newest beta (#1281): it reads GitHub's releases, which the
// checks answer.
test.describe("beta builds", () => {
  test("shows the newest beta, its files and checksums", async ({ page, seen }) => {
    await load(page, "/beta/");
    await expect(page.getByText("Built from main, commit abcdef0.")).toBeVisible();
    await expect(page.getByText("fix: the story card shows its title (#1280)")).toBeVisible();
    const links = await page.locator("[data-beta-files] a").evaluateAll((as) => as.map((a) => a.textContent.split(":")[0]));
    expect(links).toEqual(["arm64-v8a", "armeabi-v7a", "x86_64", "Universal"]);
    await expect(page.getByText(`SHA-256 ${"a".repeat(64)}`)).toBeVisible();
    expect(seen.console, "console errors").toEqual([]);
  });

  test("skips releases that are no beta, and says so when there is none", async ({ page }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases?**", (route) =>
      route.fulfill({ json: [{ ...beta, tag_name: "v1.0.0", prerelease: false }, { ...beta, tag_name: "beta-x", draft: true }] }),
    );
    await load(page, "/beta/");
    await expect(page.getByText("There is no beta right now.")).toBeVisible();
    await expect(page.locator("[data-beta-files] a")).toHaveCount(0);
  });

  test("keeps the link to GitHub when it limits the requests", async ({ page }) => {
    await page.route("https://api.github.com/repos/fzn0x/mixmusic/releases?**", (route) => route.fulfill({ status: 403, json: {} }));
    await load(page, "/beta/");
    await expect(page.getByText("GitHub limits how often it answers")).toBeVisible();
    await expect(page.getByRole("link", { name: "the betas are listed there" })).toBeVisible();
  });
});
