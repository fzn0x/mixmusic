import { expect, load, test } from "./page.js";
import { languages } from "./pages.js";

// The landing page's languages besides English, as tools/sitefinish makes
// them: each at /<dir>/, its words translated, its lang and dir, its
// addresses a folder up, the alternates search engines read, and the
// language menus. These run in Chromium alone: pages.js gives Urdu and
// Hindi every check in every browser.
const all = languages.length + 1;

test.describe("languages", () => {
  test.skip(({ browserName }) => browserName !== "chromium", "the languages' pages are checked in Chromium; pages.js checks two in every browser");

  for (const l of languages) {
    test(`the page in ${l.tag} loads, in its language, with the others`, async ({ page, seen }) => {
      await load(page, `/${l.dir}/`);
      expect(seen.console, "console errors").toEqual([]);
      expect(seen.failed, "failed requests").toEqual([]);
      expect(seen.outside, "requests outside the site").toEqual([]);
      const got = await page.evaluate(() => ({
        lang: document.documentElement.lang,
        dir: document.documentElement.dir,
        title: document.title,
        canonical: document.querySelector('link[rel="canonical"]')?.href,
        alternates: [...document.querySelectorAll('link[rel="alternate"][hreflang]')].map((a) => a.hreflang),
        menu: [...document.querySelectorAll(".lang-list a")].map((a) => [a.lang, a.getAttribute("aria-current")]),
        footer: document.querySelectorAll(".footer-langs a").length,
        wide: document.documentElement.scrollWidth > document.documentElement.clientWidth,
      }));
      expect(got.lang).toBe(l.tag);
      expect(got.dir).toBe(l.rtl ? "rtl" : "");
      expect(got.title, "the title is translated").not.toBe("MixMusic: Spotify and YouTube Music in one music player");
      expect(got.canonical).toMatch(new RegExp(`/${l.dir}/$`));
      expect(got.alternates).toHaveLength(all + 1);
      expect(got.alternates).toContain("x-default");
      expect(got.menu).toHaveLength(all);
      expect(got.menu.filter(([, current]) => current === "page")).toEqual([[l.tag, "page"]]);
      expect(got.footer).toBe(all);
      expect(got.wide, "the page is wider than the window").toBe(false);
    });
  }

  test("the English page names the others, and its menu opens them", async ({ page }) => {
    await load(page, "/");
    expect(await page.locator('link[rel="alternate"][hreflang]').count()).toBe(all + 1);
    await page.locator(".lang-menu > summary").click();
    await page.locator('.lang-list a[hreflang="pt-BR"]').click();
    await expect(page).toHaveURL(/\/pt-br\/$/);
    expect(await page.evaluate(() => document.documentElement.lang)).toBe("pt-BR");
  });

  test("the look picker calls the Glass layout as its chip does", async ({ page }) => {
    await load(page, "/id/");
    const chip = page.locator('[data-kind="layout"][data-id="glass"]');
    await expect(chip).toHaveText("Kaca");
    await chip.click();
    await expect(page.locator("[data-gallery-name]")).toContainText("Kaca");
    await expect(page.locator('.gallery-img img[alt*="Kaca"], img.gallery-img[alt*="Kaca"]').first()).toBeAttached();
  });

  // The menu drops from the globe toward the page's middle: leftward on a
  // page read left to right, rightward on one read right to left.
  for (const path of ["/", "/ur/"]) {
    test(`the language menu opens inside the window, on ${path}`, async ({ page }) => {
      await load(page, path);
      for (const width of [390, 820, 1280]) {
        await page.setViewportSize({ width, height: 800 });
        await page.locator(".lang-menu > summary").click();
        const r = await page.locator(".lang-list").boundingBox();
        expect(r, `the menu at ${width}px`).not.toBeNull();
        expect(r.x, `the menu's left edge at ${width}px`).toBeGreaterThanOrEqual(0);
        expect(r.x + r.width, `the menu's right edge at ${width}px`).toBeLessThanOrEqual(width);
        await page.locator(".lang-menu > summary").click();
        await expect(page.locator(".lang-list")).toBeHidden();
      }
    });
  }

  test("the sitemap lists every language's page, and llms.txt the docs", async ({ request }) => {
    const sitemap = await (await request.get("/sitemap.xml")).text();
    for (const l of languages) expect(sitemap).toContain(`/${l.dir}/</loc>`);
    expect(sitemap).toContain('hreflang="x-default"');
    const llms = await request.get("/llms.txt");
    expect(llms.status()).toBe(200);
    const text = await llms.text();
    expect(text.startsWith("# MixMusic\n\n> ")).toBe(true);
    expect(text).toContain("/docs/getting-started/");
    expect((await request.get("/llms-full.txt")).status()).toBe(200);
  });
});

// The Themes page and each theme's, in each language (#1637): their words
// translated, the themes' own names in English, their previews left to
// right on a page read right to left, and their links in their language.
test.describe("the Themes pages' languages", () => {
  test.skip(({ browserName }) => browserName !== "chromium", "the languages' pages are checked in Chromium");

  for (const l of languages) {
    test(`the Themes page in ${l.tag}, and a theme's`, async ({ page, seen }) => {
      await load(page, `/${l.dir}/themes/`);
      const got = await page.evaluate(() => ({
        lang: document.documentElement.lang,
        dir: document.documentElement.dir,
        canonical: document.querySelector('link[rel="canonical"]')?.href,
        alternates: document.querySelectorAll('link[rel="alternate"][hreflang]').length,
        footer: [...document.querySelectorAll(".footer-langs a")].map((a) => [a.lang, a.getAttribute("aria-current")]),
        search: document.querySelector("label[for=theme-q]")?.textContent.trim(),
        count: document.querySelector("[data-theme-count]")?.textContent,
        previews: [...document.querySelectorAll(".draw")].every((d) => getComputedStyle(d).direction === "ltr"),
        wide: document.documentElement.scrollWidth > document.documentElement.clientWidth,
        buttons: [...document.querySelectorAll(".topbar .theme-toggle, .topbar .topbar-github")].map((b) => b.getBoundingClientRect().width),
      }));
      expect(got.lang).toBe(l.tag);
      expect(got.dir).toBe(l.rtl ? "rtl" : "");
      expect(got.canonical).toMatch(new RegExp(`/${l.dir}/themes/$`));
      expect(got.alternates).toBe(all + 1);
      expect(got.footer.filter(([, current]) => current === "page")).toEqual([[l.tag, "page"]]);
      expect(got.footer).toHaveLength(all);
      expect(got.search, "the search's label is translated").not.toBe("Search");
      expect(got.count, "the count is in the page's language").not.toMatch(/ themes$/);
      expect(got.previews, "the previews read left to right").toBe(true);
      expect(got.wide, "the page is wider than the window").toBe(false);
      expect(Math.min(...got.buttons), "the bar's buttons keep their size").toBeGreaterThanOrEqual(40);
      const dracula = page.locator(".theme-card-name a", { hasText: "Dracula" }).first();
      await expect(dracula).toHaveAttribute("href", new RegExp(`/${l.dir}/themes/dracula/$`));
      await dracula.click();
      await expect(page).toHaveURL(new RegExp(`/${l.dir}/themes/dracula/$`));
      await expect(page.locator("h1")).toHaveText("Dracula");
      await expect(page.locator("h1")).toHaveAttribute("lang", "en");
      expect(await page.evaluate(() => document.documentElement.lang)).toBe(l.tag);
      await expect(page.locator(".theme-back a")).toHaveAttribute("href", new RegExp(`/${l.dir}/themes/$`));
      expect(seen.console, "console errors").toEqual([]);
      expect(seen.failed, "failed requests").toEqual([]);
      expect(seen.outside, "requests outside the site").toEqual([]);
    });
  }

  test("the sitemap lists each language's Themes pages", async ({ request }) => {
    const sitemap = await (await request.get("/sitemap.xml")).text();
    for (const l of languages) {
      expect(sitemap).toContain(`/${l.dir}/themes/</loc>`);
      expect(sitemap).toContain(`/${l.dir}/themes/dracula/</loc>`);
    }
  });
});
