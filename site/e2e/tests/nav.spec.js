import { expect, load, test } from "./page.js";
import { languages } from "./pages.js";

// The bar at the top of a page stays on one line, inside itself, at every
// width, and not only at the phone's and the desktop's (#426): the home
// page's nav wrapped out of its bar at about 820 px. The home page's bar
// holds in each of its languages too, whose words are longer or shorter
// than English's (app.js fits it); those run in Chromium alone.
const bars = [
  { name: "home", path: "/", bar: ".appbar-inner" },
  { name: "docs", path: "/docs/", bar: ".topbar" },
  { name: "Themes", path: "/themes/", bar: ".topbar" },
  ...languages.map((l) => ({ name: `home in ${l.tag}`, path: `/${l.dir}/`, bar: ".appbar-inner", chromium: true })),
];
const widths = [480, 600, 700, 761, 800, 820, 860, 900, 920, 940, 960, 980, 1000, 1080, 1100, 1280, 1440];

for (const { name, path, bar, chromium } of bars) {
  test(`the ${name} page's top bar keeps its labels on one line inside it, at every width`, async ({ page, browserName }) => {
    test.skip(chromium && browserName !== "chromium", "the languages' bars are checked in Chromium");
    // WebKit on Linux draws the home page's frames slowly, about one a
    // second with all it moves, and this waits one at each of 14 widths.
    test.slow(browserName === "webkit", "WebKit draws the home page's frames slowly");
    await load(page, path);
    const bad = [];
    for (const width of widths) {
      await page.setViewportSize({ width, height: 800 });
      // A frame for the bar to fit itself to the width: app.js fits it as
      // the frame sees its new width.
      await page.evaluate(() => new Promise((done) => requestAnimationFrame(done)));
      const found = await page.evaluate((selector) => {
        const box = document.querySelector(selector).getBoundingClientRect();
        const out = [];
        for (const el of document.querySelector(selector).querySelectorAll("a, button, summary")) {
          const r = el.getBoundingClientRect();
          // What is hidden, or clipped to nothing for a screen reader, takes no room.
          if (!r.width || !r.height || r.width <= 1) continue;
          const name = el.textContent.trim().replace(/\s+/g, " ").slice(0, 20) || el.getAttribute("aria-label");
          if (r.top < box.top - 0.5 || r.bottom > box.bottom + 0.5) out.push(`${name} is outside the bar vertically (${Math.round(r.top)}-${Math.round(r.bottom)} in ${Math.round(box.top)}-${Math.round(box.bottom)})`);
          if (r.left < -0.5 || r.right > innerWidth + 0.5) out.push(`${name} is outside the window (${Math.round(r.left)}-${Math.round(r.right)} in ${innerWidth})`);
          // A label that wrapped is taller than one line of its text.
          const line = parseFloat(getComputedStyle(el).lineHeight) || parseFloat(getComputedStyle(el).fontSize) * 1.3;
          if (el.matches("nav a") && r.height > line + 24) out.push(`${name} wraps onto ${Math.round(r.height / line)} lines`);
        }
        if (document.documentElement.scrollWidth > document.documentElement.clientWidth) {
          // What makes it wider: the outermost of what reaches past the
          // window's edge, but what a box that ends inside it clips.
          const clipped = (el) => {
            for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
              if (getComputedStyle(a).overflowX !== "visible" && a.getBoundingClientRect().right <= innerWidth + 0.5) return true;
            }
            return false;
          };
          const past = (el) => el.getBoundingClientRect().right > innerWidth + 0.5;
          const wide = [...document.body.querySelectorAll("*")]
            .filter((el) => el.getBoundingClientRect().width > 0 && past(el) && !past(el.parentElement) && !clipped(el))
            .slice(0, 3)
            .map((el) => `${el.localName}${el.id ? `#${el.id}` : ""}${[...el.classList].map((c) => `.${c}`).join("")} to ${Math.round(el.getBoundingClientRect().right)}`);
          out.push(`the page is wider than the window${wide.length ? ` (${wide.join(", ")})` : ""}`);
        }
        return out;
      }, bar);
      bad.push(...found.map((f) => `at ${width}px: ${f}`));
    }
    expect(bad).toEqual([]);
  });
}

// The docs' bar hides its nav below 980 px for its search field, which needs
// script: without it the field doesn't show, and the nav stays, GitHub at the
// bar's end.
test("the docs' bar without script keeps its nav from 900 px", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.route("https://api.github.com/**", (route) => route.abort());
  await page.goto("/docs/");
  for (const width of [900, 940, 979]) {
    await page.setViewportSize({ width, height: 800 });
    await expect(page.locator(".topbar-nav"), `the nav at ${width} px`).toBeVisible();
    const right = await page.locator(".topbar-github").evaluate((el) => el.getBoundingClientRect().right);
    expect(right, `GitHub's right edge at ${width} px`).toBeGreaterThan(width - 40);
    expect(right, `GitHub's right edge at ${width} px`).toBeLessThanOrEqual(width);
  }
  await context.close();
});
