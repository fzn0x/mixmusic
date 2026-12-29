import AxeBuilder from "@axe-core/playwright";
import { expect, load, test } from "./page.js";

// The feature cards that act out what they do (#358): the tiles of "What's new"
// and of "Features", and the plugin card of "Make it yours". Their pictures play on their own,
// again and again, while they are well in the window, go back to their
// start out of it, and hold where they are while hovered or focused. Under
// reduced motion each shows how it ends, and nothing plays.
const card = (page, heading) => page.locator(".bento .tile, .columns .column", { has: page.locator("h3", { hasText: heading }) });
const reduced = (page) => page.evaluate(() => matchMedia("(prefers-reduced-motion: reduce)").matches);
const hoverless = (page) => page.evaluate(() => matchMedia("(hover: none)").matches);
// center puts a card in the middle of the window at once: the page scrolls
// smoothly, which takes WebKit a while from far away.
const center = (loc) => loc.evaluate((el) => el.scrollIntoView({ block: "center", behavior: "instant" }));
// Longer than any wait between two changes of a picture, as tiles.js
// plays them: a picture that didn't change for that long is held.
const held = 3500;
// How long a round of Downloads may take: WebKit on a busy runner keeps
// the steps' timers late, and a card starts after those that came in with
// it.
const round = { timeout: 10_000 };
const headings = [
  // What's new
  "Audio quality",
  "The Glass layout",
  "Song credits",
  "By ear and by keyboard",
  "Floating lyrics",
  "Listen with friends",
  "On your phone and TV",
  "Private session",
  // Features
  "Internet radio",
  "Exclusive mode",
  "Your music server",
  "Automix",
  "Remote control",
  "Casting",
  "Lyrics in your language",
  "Downloads",
  "Layouts",
  "Music on your computer",
  "AI assistants",
  "5.1 surround",
  "A player around the notch",
  "Your year",
  "Podcasts",
  "Speed",
  "No ads",
  // Make it yours
  "Add a plugin",
];

test("each card has one picture, hidden from assistive technology and marked for the reduced-motion check", async ({ page }) => {
  await load(page, "/");
  for (const heading of headings) {
    const art = card(page, heading).locator(".tile-act");
    await expect(art, `${heading}'s picture`).toHaveCount(1);
    await expect(art).toHaveAttribute("aria-hidden", "true");
    await expect(art).toHaveAttribute("data-motion", "");
  }
});

test("a card plays on its own, again and again, once in the window, and is back at its start out of it", async ({ page }) => {
  await load(page, "/");
  const downloads = card(page, "Downloads");
  const percent = downloads.locator("[data-percent]");
  if (await reduced(page)) {
    await center(downloads);
    await page.waitForTimeout(held);
    await expect(percent, "under reduced motion it shows how it ends").toHaveText("100%");
    await expect(downloads, "and the card takes no focus").not.toHaveAttribute("tabindex", /.*/);
    return;
  }
  await expect(percent, "out of the window, it waits at its start").toHaveText("40%");
  await center(downloads);
  await expect(percent).toHaveText("100%", round);
  await expect(percent, "back at its start").toHaveText("40%", round);
  await expect(percent, "and again").toHaveText("100%", round);
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await expect(percent, "out of the window, back at its start").toHaveText("40%", { timeout: 3000 });
});

test("every card's picture moves on once in the window", async ({ page }) => {
  test.setTimeout(120_000);
  await load(page, "/");
  test.skip(await reduced(page), "under reduced motion nothing plays");
  for (const heading of headings) {
    const art = card(page, heading).locator(".tile-act");
    await center(card(page, heading));
    const first = await art.innerHTML();
    await expect.poll(() => art.innerHTML(), { message: `${heading}'s picture moves on`, timeout: 8000 }).not.toBe(first);
  }
});

test("hovering a card holds it where it is, and leaving it lets it go on", async ({ page }) => {
  await load(page, "/");
  test.skip(await reduced(page), "under reduced motion nothing plays");
  test.skip(await hoverless(page), "nothing hovers here");
  const downloads = card(page, "Downloads");
  const percent = downloads.locator("[data-percent]");
  await center(downloads);
  await expect(percent).toHaveText("100%", round);
  await downloads.hover();
  const at = await percent.textContent();
  await page.waitForTimeout(held);
  await expect(percent, "hovered, it held").toHaveText(at);
  await page.mouse.move(0, 0);
  await expect(percent, "and goes on once left").not.toHaveText(at, round);
});

test("the keyboard's focus holds a card too", async ({ page }) => {
  await load(page, "/");
  test.skip(await reduced(page), "under reduced motion nothing plays");
  const radio = card(page, "Internet radio");
  const station = radio.locator(".ta-flip strong");
  const at = () => station.textContent();
  await center(radio);
  await expect(station, "it plays: the needle is at the next station").toHaveText("Night Owl Jazz", round);
  // A key first, so that the focus that follows is the keyboard's.
  await page.keyboard.press("Shift");
  await radio.focus();
  await expect(radio).toBeFocused();
  const was = await at();
  await page.waitForTimeout(held);
  expect(await at(), "focused, it held").toBe(was);
  // The focus leaves without scrolling the card away, as Tab may: out of the
  // window, it would go back to its start.
  await radio.evaluate((el) => el.blur());
  await expect.poll(at, { message: "and goes on once the focus left", ...round }).not.toBe(was);
});

test("the words of the pictures can be read in either scheme", async ({ page }) => {
  // The pictures stay dark in the light scheme: their words must not take
  // the page's dark ink. They are read at rest, as reduced motion shows
  // them: playing, they fade from one to the next, whose colours halfway
  // axe would read.
  await page.emulateMedia({ reducedMotion: "reduce" });
  await load(page, "/");
  await expect(card(page, "Your year").locator("[data-minutes]"), "the pictures are drawn as they end").toHaveText("12,480", round);
  const result = await new AxeBuilder({ page }).include(".tile-act").withRules(["color-contrast"]).analyze();
  const nodes = (found) => found.flatMap((rule) => rule.nodes);
  expect(nodes(result.passes).length, "axe reads the pictures' words").toBeGreaterThan(headings.length);
  expect(nodes(result.violations).map((n) => `${n.target.join(" ")}: ${n.any[0]?.message}`)).toEqual([]);
  // Those axe can't tell, as what lies over or under them takes part: the
  // sung words, whose colour lies over the plain one, and the dimmed history.
  const unsure = nodes(result.incomplete).map((n) => n.target.join(" "));
  expect(await page.evaluate(faint, unsure), "the words axe can't tell").toEqual([]);
});

// faint returns those of the elements of a page whose words are under 4.5:1
// on what they lie on, each as drawn: its colour, dimmed as the elements
// around it are, over the grounds from its picture's own up to it.
const faint = (selectors) => {
  const rgba = (css) => {
    const c = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    c.fillStyle = css;
    c.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = c.getImageData(0, 0, 1, 1).data;
    return [r, g, b, a / 255];
  };
  const over = ([r, g, b, a], under) => [r, g, b].map((v, i) => v * a + under[i] * (1 - a));
  const light = (rgb) => {
    const [r, g, b] = rgb.map((v) => v / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  return selectors.filter((selector) => {
    const el = document.querySelector(selector);
    const around = [];
    for (let e = el; e; e = e.classList.contains("tile-act") ? null : e.parentElement) around.unshift(getComputedStyle(e));
    let ground = [0, 0, 0];
    let opacity = 1;
    for (const style of around) {
      opacity *= Number(style.opacity);
      const [r, g, b, a] = rgba(style.backgroundColor);
      ground = over([r, g, b, a * opacity], ground);
    }
    const [r, g, b, a] = rgba(getComputedStyle(el).color);
    // A plain word under its sung colour isn't seen.
    if (el.matches(".w.is-sung")) return false;
    const [hi, lo] = [light(over([r, g, b, a * opacity], ground)), light(ground)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05) < 4.5;
  });
};

// The longest line wraps on a phone, the shorter ones don't. The lines are
// put there by the test, at once, so that it needs no wait for a round.
test("the picture of what a screen reader reads keeps its height", async ({ page }) => {
  await load(page, "/");
  const art = card(page, "By ear and by keyboard").locator(".tile-act");
  for (const width of [320, 390, 412, 1280]) {
    await page.setViewportSize({ width, height: 844 });
    const heights = await art.evaluate((el) => {
      const [key, heard] = [el.querySelector("[data-key]"), el.querySelector("[data-heard]")];
      return [
        ["Tab", "Neon Tide, Kaori Ume, button, 1 of 3"],
        ["↓", "Slow Static, Mira Vale, button, 2 of 3"],
        ["↓", "Paper Planets, Velvet Ferries, button, 3 of 3"],
        ["Enter", "Paper Planets, Velvet Ferries, button, playing, 3 of 3"],
      ].map(([pressed, line]) => {
        key.textContent = pressed;
        heard.textContent = line;
        return el.offsetHeight;
      });
    });
    expect(new Set(heights).size, `heights at ${width}px: ${heights}`).toBe(1);
  }
});

test("on a touch screen the cards play on their own too", async ({ browser, browserName, baseURL }) => {
  test.skip(browserName !== "chromium", "only Chromium takes mobile emulation");
  test.skip(test.info().project.use.reducedMotion === "reduce", "under reduced motion nothing plays");
  const context = await browser.newContext({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 }, baseURL });
  const page = await context.newPage();
  await page.route("https://api.github.com/**", (route) => route.fulfill({ json: { stargazers_count: 1, tag_name: "v0.0.0", assets: [] } }));
  await load(page, "/");
  expect(await hoverless(page), "the emulation has no hover").toBe(true);
  const downloads = card(page, "Downloads");
  const percent = downloads.locator("[data-percent]");
  await center(downloads);
  await expect(percent).toHaveText("100%", round);
  await expect(percent, "and again").toHaveText("40%", round);
  await context.close();
});
