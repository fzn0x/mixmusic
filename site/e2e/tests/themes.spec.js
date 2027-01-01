import { expect, load, test } from "./page.js";

// The Themes page and a theme's (#1625), made by tools/sitethemes from
// builtin/themes and community/themes: Dracula is the community's and says
// what it's based on, Mix is built in.
const cards = (page) => page.locator(".theme-card");
const shown = (page) => page.locator(".theme-card:not([hidden])");
const names = (page) => shown(page).locator(".theme-card-name").allInnerTexts();

test.describe("the Themes page", () => {
  test("lists every theme, newest first, each a heading, a link and a drawing", async ({ page, seen }) => {
    await load(page, "/themes/");
    const total = await cards(page).count();
    expect(total, "themes").toBeGreaterThan(15);
    await expect(page.locator("[data-theme-count]")).toHaveText(`${total} themes`);
    const dates = await cards(page).evaluateAll((cs) => cs.map((c) => Date.parse(c.dataset.date)));
    expect(dates.every(Number.isFinite), "every card's date reads").toBe(true);
    expect(dates, "newest first").toEqual([...dates].sort((a, b) => b - a));
    // The order the page was built in, as without the script: themes of one
    // day, as Material and Material Dark, keep it.
    const built = (cs) => cs.map((c) => Number(c.dataset.order));
    const ordinal = Array.from({ length: total }, (_, i) => i + 1);
    expect(await cards(page).evaluateAll(built), "the built order").toEqual(ordinal);
    await page.getByLabel("Sort").selectOption("name");
    await page.getByLabel("Sort").selectOption("newest");
    expect(await cards(page).evaluateAll(built), "the built order, again").toEqual(ordinal);
    const dracula = page.getByRole("link", { name: "Dracula", exact: true });
    await expect(dracula).toHaveAttribute("href", /\/themes\/dracula\/$/);
    await expect(page.getByRole("heading", { name: "Dracula", level: 2 })).toBeVisible();
    // The drawings are pictures, hidden from screen readers.
    expect(await page.locator(".theme-card .draw:not([aria-hidden=true])").count(), "drawings read out").toBe(0);
    expect(seen.console, "console errors").toEqual([]);
  });

  test("searches by name, author and tag, and keeps the search in the address", async ({ page }) => {
    await load(page, "/themes/");
    const search = page.getByRole("searchbox", { name: "Search" });
    await search.fill("dracula");
    expect(await names(page)).toEqual(["Dracula"]);
    await expect(page).toHaveURL(/\/themes\/\?q=dracula$/);
    await expect(page.locator("[data-theme-count]")).toHaveText(/^1 of \d+ themes$/);
    await search.fill("ABUAMAR");
    expect(await names(page), "by its author, in any case").toEqual(["Dracula"]);
    // Tags in no theme's name or author: the themes found are those of the
    // tag, as more come to the community.
    const tagged = (tag) => shown(page).evaluateAll((cs, t) => cs.every((c) => c.dataset.tags.split(" ").includes(t)), tag);
    await search.fill("space");
    expect(await names(page), "by a tag").toContain("Blue Galaxy");
    expect(await tagged("space"), "only themes of the tag").toBe(true);
    await search.fill("minimal");
    expect(await names(page), "by a tag").toContain("Paper Mint");
    expect(await tagged("minimal"), "only themes of the tag").toBe(true);
  });

  test("filters by look, maker and tag, sorts by name, and goes back through each choice", async ({ page }) => {
    await load(page, "/themes/");
    const total = await cards(page).count();
    await page.getByLabel("Look").selectOption("light");
    expect(await shown(page).evaluateAll((cs) => [...new Set(cs.map((c) => c.dataset.scheme))])).toEqual(["light"]);
    await expect(page).toHaveURL(/\?scheme=light$/);
    await page.getByLabel("Made by").selectOption("community");
    expect(await shown(page).evaluateAll((cs) => [...new Set(cs.map((c) => `${c.dataset.scheme} ${c.dataset.source}`))])).toEqual(["light community"]);
    await page.getByLabel("Sort").selectOption("name");
    await expect(page).toHaveURL(/\?scheme=light&source=community&sort=name$/);

    await page.goBack();
    await expect(page).toHaveURL(/\?scheme=light&source=community$/);
    await expect(page.getByLabel("Sort")).toHaveValue("newest");
    await page.goBack();
    await page.goBack();
    await expect(page.getByLabel("Look")).toHaveValue("");
    await expect(shown(page)).toHaveCount(total);

    // By name, over the dark themes, which newest first orders otherwise.
    await page.getByLabel("Look").selectOption("dark");
    const newest = await names(page);
    await page.getByLabel("Sort").selectOption("name");
    const sorted = await names(page);
    expect(sorted.length, "dark themes").toBeGreaterThan(5);
    expect(sorted).toEqual([...sorted].sort((a, b) => a.localeCompare(b, undefined, { sensitivity: "base" })));
    expect(sorted, "a new order").not.toEqual(newest);
  });

  test("opens at the search an address names, and says when nothing matches", async ({ page }) => {
    await load(page, "/themes/?source=community&tag=neon&q=nights");
    await expect(page.getByLabel("Made by")).toHaveValue("community");
    await expect(page.getByLabel("Tag")).toHaveValue("neon");
    await expect(page.getByRole("searchbox", { name: "Search" })).toHaveValue("nights");
    expect(await names(page)).toEqual(["Neon Nights"]);

    await load(page, "/themes/?q=no-theme-is-called-this&tag=not-a-tag");
    await expect(page.getByLabel("Tag"), "a tag no theme has").toHaveValue("");
    await expect(page.getByText("No theme matches.")).toBeVisible();
    await page.getByRole("button", { name: "Clear the search and filters" }).click();
    await expect(page.getByText("No theme matches.")).toBeHidden();
    await expect(shown(page)).toHaveCount(await cards(page).count());
    await expect(page.getByRole("searchbox", { name: "Search" })).toBeFocused();
    await expect(page).toHaveURL(/\/themes\/$/);
  });

  test("shows every theme without JavaScript, and no controls", async ({ browser }) => {
    const context = await browser.newContext({ javaScriptEnabled: false });
    const page = await context.newPage();
    await page.route("https://api.github.com/**", (route) => route.abort());
    await page.goto("/themes/");
    const total = await page.locator(".theme-card").count();
    expect(total, "themes").toBeGreaterThan(15);
    await expect(page.locator(".theme-card:visible")).toHaveCount(total);
    await expect(page.getByRole("search")).toBeHidden();
    await context.close();
  });

  test("fits a 320-pixel screen", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    for (const path of ["/themes/", "/themes/dracula/", "/themes/mix/"]) {
      await load(page, path);
      const [scroll, client] = await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.clientWidth]);
      expect(scroll, `${path} is wider than 320 pixels`).toBeLessThanOrEqual(client);
    }
  });
});

test.describe("a theme's page", () => {
  test("of the community's: opens the marketplace at it, credits what it's based on, and tells its colours", async ({ page, seen }) => {
    await load(page, "/themes/dracula/");
    await expect(page.getByRole("heading", { name: "Dracula", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Open in MixMusic" })).toHaveAttribute("href", "mixmusic://marketplace/themes?theme=dracula");
    await expect(page.getByRole("link", { name: "Download MixMusic" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Dracula", exact: true })).toHaveAttribute("href", "https://github.com/dracula/dracula-theme");
    await expect(page.getByRole("link", { name: "On GitHub" })).toHaveAttribute("href", "https://github.com/fzn0x/mixmusic/tree/main/community/themes/dracula");
    await expect(page.getByRole("table", { name: "The colours of theme.json, by their names there" }).locator("tbody tr")).toHaveCount(18);
    await expect(page.getByRole("table", { name: "The contrast of each pair" }).locator("tbody tr")).toHaveCount(14);
    // Home, Now playing and the lyrics, each drawn and named.
    await expect(page.locator(".theme-drawing figcaption")).toHaveText(["Home", "Now playing", "The full-screen lyrics, in MixMusic's Spotlight style"]);
    expect(await page.locator(".theme-drawing .draw:not([aria-hidden=true])").count(), "drawings read out").toBe(0);
    await page.getByRole("link", { name: "All themes" }).click();
    await expect(page).toHaveURL(/\/themes\/$/);
    expect(seen.console, "console errors").toEqual([]);
  });

  test("of one MixMusic comes with: opens Settings › Appearance, under the repository's licence", async ({ page }) => {
    await load(page, "/themes/mix/");
    await expect(page.getByRole("link", { name: "Open in MixMusic" })).toHaveAttribute("href", "mixmusic://settings/appearance");
    await expect(page.getByText("this opens Settings › Appearance, where you choose it", { exact: false })).toBeVisible();
    await expect(page.locator(".theme-about")).toContainText("MIT OR GPL-3.0-only");
    await expect(page.locator(".theme-about")).not.toContainText("Based on");
    await expect(page.getByRole("link", { name: "On GitHub" })).toHaveAttribute("href", "https://github.com/fzn0x/mixmusic/tree/main/builtin/themes/mix");
  });

  test("is drawn in the theme's own colours and corners", async ({ page }) => {
    await load(page, "/themes/dracula/");
    const drawn = await page.locator(".draw-home").first().evaluate((el) => {
      const tile = el.querySelector(".draw-tile.t2");
      return { ground: getComputedStyle(el).backgroundColor, tile: getComputedStyle(tile).backgroundColor, ink: getComputedStyle(tile).color };
    });
    // Dracula's bg #282a36, tile-2 #ff79c6 and tile-text #282a36.
    expect(drawn).toEqual({ ground: "rgb(40, 42, 54)", tile: "rgb(255, 121, 198)", ink: "rgb(40, 42, 54)" });
  });

  test("draws a theme's lyrics in its bundled face", async ({ page, seen }) => {
    await load(page, "/themes/dynamic-background/");
    const loaded = await page.evaluate(() => [...document.fonts].some((f) => f.family.replace(/^['"]|['"]$/g, "") === "Inter Display Bold" && f.status === "loaded"));
    expect(loaded, "Inter Display Bold loaded for Dynamic Background's lyrics").toBe(true);
    expect(seen.failed, "failed requests").toEqual([]);
    expect(seen.console, "console errors").toEqual([]);
  });
});
