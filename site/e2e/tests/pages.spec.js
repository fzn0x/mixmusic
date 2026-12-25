import AxeBuilder from "@axe-core/playwright";
import { expect, load, test } from "./page.js";
import { pages } from "./pages.js";

// Rules of axe that are turned off, each with its reason. None for now.
const off = [];

// Each page loads once, and its checks run on that load, each a step
// of its own (#1207): loading a page for each check took most of the time
// they took together. A check that fails names itself, as its step, and
// the page, and the checks after it still run.
for (const { name, path } of pages) {
  test.describe(name, () => {
    test("passes the checks of a page", async ({ page, seen }) => {
      await load(page, path);

      await test.step("loads without console errors, failed requests or outside calls", async () => {
        expect.soft(seen.console, "console errors").toEqual([]);
        expect.soft(seen.failed, "failed requests").toEqual([]);
        expect.soft(seen.outside, "requests to addresses outside the site").toEqual([]);
      });

      await test.step("names its one address to search engines, unless they skip it", async () => {
        const [canonical, robots] = await page.evaluate(() => [document.querySelector("link[rel=canonical]")?.href, document.querySelector("meta[name=robots]")?.content]);
        if (robots !== "noindex") expect.soft(canonical, "canonical link").toBe(`https://mixmusic.functionx.dev${path}`);
      });

      await test.step("does not scroll sideways", async () => {
        const wide = await page.evaluate(() => {
          const root = document.documentElement;
          const out = [];
          // What reaches past the window's right edge, to name the culprit.
          for (const el of document.body.querySelectorAll("*")) {
            const r = el.getBoundingClientRect();
            if (r.width && r.right > root.clientWidth + 1 && getComputedStyle(el).position !== "fixed") {
              out.push(`${el.tagName.toLowerCase()}${el.className && typeof el.className === "string" ? "." + el.className.trim().split(/\s+/).join(".") : ""} reaches ${Math.round(r.right)}`);
            }
          }
          return { scroll: root.scrollWidth, client: root.clientWidth, out: out.slice(0, 8) };
        });
        expect.soft(wide.scroll, `the page is wider than the window (${wide.out.join("; ")})`).toBeLessThanOrEqual(wide.client);
      });

      // Before the images' check, which scrolls: axe sees the page as it
      // loaded, back at the top.
      await test.step("has no accessibility violations", async () => {
        try {
          const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"]).disableRules(off).analyze();
          const found = result.violations.map((v) => `${v.id} (${v.impact}): ${v.help}\n    ${v.nodes.slice(0, 4).map((n) => n.target.join(" ")).join("\n    ")}`);
          expect.soft(found, "axe violations").toEqual([]);
        } catch (err) {
          expect.soft(String(err), "axe failed to run").toBe("");
        }
      });

      await test.step("every image has an alt and loads", async () => {
        const bad = await page.evaluate(async () => {
          // Lazy images start to load as they near the window: each is
          // brought near, and given a while.
          const out = [];
          for (const img of document.images) {
            if (!img.hasAttribute("alt")) out.push(`no alt: ${img.currentSrc || img.src}`);
            img.scrollIntoView({ block: "center" });
            const done = () => img.complete && img.naturalWidth > 0;
            for (let i = 0; i < 100 && !done(); i++) await new Promise((r) => setTimeout(r, 50));
            if (!done()) out.push(`not loaded: ${img.currentSrc || img.src}`);
          }
          return out;
        });
        expect.soft(bad, "images").toEqual([]);
      });
    });
  });
}
