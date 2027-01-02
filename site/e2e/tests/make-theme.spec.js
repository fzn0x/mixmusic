import { readFileSync } from "node:fs";
import { expect, load, test } from "./page.js";

// Make a theme in the browser (#1634): it starts from Mix, draws what one
// types at once, measures the pairs and fixes one under 4.5:1, and gives the
// theme as a zip, a link and a file to propose on GitHub, once the
// marketplace would take it (#1936).
const colour = (page, key) => page.getByLabel(key, { exact: true });
const status = (page) => page.locator("[data-make-contrast-status]");
// The colours MixMusic reads, as internal/colors/testdata/parse.json keeps
// them: the Go tests read the same file.
const cases = JSON.parse(readFileSync(new URL("../../../internal/colors/testdata/parse.json", import.meta.url), "utf8"));
const linkTo = (theme) => `/make-a-theme/#t=${Buffer.from(JSON.stringify(theme)).toString("base64url")}`;
// fixAll takes each colour the page offers until every pair reads.
const fixAll = async (page) => {
  const use = page.getByRole("button", { name: /^Use #[0-9a-f]{6} for / });
  while (await use.count()) await use.first().click();
};
// The CRC-32 of zip files.
const crc32 = (bytes) => {
  let c = 0xffffffff;
  for (const b of bytes) {
    c ^= b;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  }
  return (c ^ 0xffffffff) >>> 0;
};

test.describe("make a theme", () => {
  test("starts from Mix and draws what one types", async ({ page, seen }) => {
    await load(page, "/make-a-theme/");
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Mix remix");
    await expect(page.getByLabel("Id, its folder's name")).toHaveValue("mix-remix");
    await colour(page, "accent").fill("#ff0000");
    const play = page.locator(".make-preview .draw-play").first();
    await expect.poll(() => play.evaluate((el) => getComputedStyle(el).backgroundColor)).toBe("rgb(255, 0, 0)");
    // A colour on its way keeps the last good one in the drawing.
    await colour(page, "accent").fill("#ff000");
    await expect(colour(page, "accent")).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("[data-make-problems] li", { hasText: "Not a colour: accent." })).toBeVisible();
    expect(await play.evaluate((el) => getComputedStyle(el).backgroundColor)).toBe("rgb(255, 0, 0)");
    await page.getByLabel("Corners, in pixels").fill("20");
    await expect.poll(() => page.locator(".make-preview .draw").first().evaluate((el) => el.style.getPropertyValue("--radius").trim())).toBe("20px");
    expect(seen.console, "console errors").toEqual([]);
  });

  test("starts from another theme, and keeps what one wrote", async ({ page }) => {
    await load(page, "/make-a-theme/");
    await page.getByLabel("Your name").fill("Someone");
    await page.getByLabel("What it is, in a sentence").fill("Mine, darker.");
    await page.getByLabel("calm").check();
    await page.getByLabel("A theme").selectOption("dracula");
    await expect(colour(page, "bg")).toHaveValue("#282a36");
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Dracula remix");
    await expect(page.getByLabel("Id, its folder's name")).toHaveValue("dracula-remix");
    await expect(page.getByLabel("Your name")).toHaveValue("Someone");
    await expect(page.getByLabel("What it is, in a sentence")).toHaveValue("Mine, darker.");
    await expect(page.getByLabel("calm")).toBeChecked();
  });

  test("reads colours as MixMusic does", async ({ page }) => {
    await load(page, "/make-a-theme/");
    const read = await page.evaluate(
      (ins) =>
        ins.map((s) => {
          const c = globalThis.MixMusicColors.parse(s);
          return c ? "#" + [c.r, c.g, c.b, c.a].map((v) => v.toString(16).padStart(2, "0")).join("") : null;
        }),
      cases.map((c) => c.in),
    );
    expect(read).toEqual(cases.map((c) => c.out));
    // What a browser reads and MixMusic doesn't is no colour.
    await colour(page, "accent").fill("oklch(0.6 0 none)");
    await expect(colour(page, "accent")).toHaveAttribute("aria-invalid", "true");
    await colour(page, "accent").fill("rgb(255, 0, 0)");
    await expect(colour(page, "accent")).toHaveAttribute("aria-invalid", "false");
  });

  test("keeps a link's typefaces out of the page's styles", async ({ page, seen }) => {
    await load(page, linkTo({ name: "Sly", id: "sly", author: "a", description: "d", colors: {}, fonts: { body: "a\\", display: ";background-image:url(https://example.invalid/p);x:" } }));
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Sly");
    const draw = page.locator(".make-preview .draw").first();
    expect(await draw.evaluate((el) => getComputedStyle(el).backgroundImage)).toBe("none");
    await expect(page.locator("[data-make-problems] li", { hasText: "typeface isn't a font list" })).toHaveCount(2);
    expect(seen.outside).toEqual([]);
  });

  test("opens a link's theme, in a new tab or the same one, whatever it holds", async ({ page, seen }) => {
    await load(page, linkTo({ name: "Odd", id: "odd", tags: 5, colors: "none" }));
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Odd");
    await expect(page.getByRole("button", { name: "Download" })).toBeDisabled();
    const paste = (theme) => page.evaluate((hash) => (location.hash = hash), linkTo(theme).split("#")[1]);
    await paste({ name: "Pasted", id: "pasted" });
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Pasted");
    await expect(page.getByLabel("A theme")).toHaveValue("");
    // A name that is no text, with no id.
    await paste({ name: 5 });
    await expect(page.getByLabel("Id, its folder's name")).toHaveValue("5");
    expect(seen.console, "console errors").toEqual([]);
  });

  test("opens the link it was opened with again, after Copy link", async ({ page }) => {
    await load(page, "/make-a-theme/");
    await page.getByLabel("Your name").fill("Someone");
    await page.getByLabel("What it is, in a sentence").fill("Mine.");
    await page.getByRole("button", { name: "Copy link" }).click();
    await expect(page).toHaveURL(/#t=[A-Za-z0-9_-]+$/);
    const first = page.url();
    const accent = await colour(page, "accent").inputValue();
    await page.goto("about:blank");
    await page.goto(first);
    await expect(colour(page, "accent")).toHaveValue(accent);
    await colour(page, "accent").fill("#654321");
    await page.getByRole("button", { name: "Copy link" }).click();
    await expect(page).not.toHaveURL(first);
    await page.evaluate((hash) => (location.hash = hash), new URL(first).hash);
    await expect(colour(page, "accent")).toHaveValue(accent);
  });

  test("holds GitHub back until the marketplace would take the theme", async ({ page }) => {
    await load(page, "/make-a-theme/");
    await page.getByLabel("Your name").fill("Someone");
    await page.getByLabel("What it is, in a sentence").fill("Mix, a little greyer.");
    const github = page.locator("[data-make-github]");
    await expect(github).toHaveAttribute("href", /^https:\/\/github\.com\/fzn0x\/mixmusic\/new\/main\/community\/themes\?/);
    await colour(page, "text-muted").fill("#333333");
    await expect(github).not.toHaveAttribute("href");
    await expect(github).toHaveAttribute("aria-disabled", "true");
    await expect(page.locator("[data-make-market-problems] li")).toHaveText(["3 pairs are under 4.5:1: the marketplace takes a theme once every pair reads."]);
    // MixMusic plays it all the same.
    await expect(page.getByRole("button", { name: "Download" })).toBeEnabled();
    await fixAll(page);
    await expect(github).toHaveAttribute("href", /^https:\/\/github\.com\//);
    // An id another theme of the marketplace has.
    const taken = await page.evaluate(() => JSON.parse(document.getElementById("theme-data").textContent).themes.find((t) => !t.builtin).id);
    await page.getByLabel("Id, its folder's name").fill(taken);
    await expect(page.locator("[data-make-market-problems] li")).toHaveText(["A theme of the marketplace has this id: choose another."]);
    await expect(github).not.toHaveAttribute("href");
  });

  test("tells a pair under 4.5:1, and offers the nearest colour that reads", async ({ page }) => {
    await load(page, "/make-a-theme/");
    await expect(status(page)).toHaveText("Every pair reads.");
    await colour(page, "text-muted").fill("#333333");
    await expect(status(page)).toHaveText(/^3 pairs are under 4\.5:1\.$/);
    await page.getByRole("button", { name: /^Use #[0-9a-f]{6} for text-muted$/ }).first().click();
    await expect(status(page)).toHaveText("Every pair reads.");
    await expect(colour(page, "text-muted")).toBeFocused();
  });

  test("asks for what a theme needs before it goes", async ({ page }) => {
    await load(page, "/make-a-theme/");
    const download = page.getByRole("button", { name: "Download" });
    await expect(download).toBeDisabled();
    await expect(page.locator("[data-make-problems] li")).toHaveText(["Your name is needed, as its author.", "A sentence on what it is is needed."]);
    await page.getByLabel("Your name").fill("Someone");
    await page.getByLabel("What it is, in a sentence").fill("Mix, a little redder.");
    await expect(download).toBeEnabled();
    await page.getByLabel("Id, its folder's name").fill("my-look");
    await expect(page.locator("[data-make-problems] li")).toHaveText(["An id that starts with my- is of a look somebody saved: choose another."]);
    await page.getByLabel("Id, its folder's name").fill("mix");
    await expect(page.locator("[data-make-problems] li")).toHaveText(["A theme MixMusic comes with has this id: choose another."]);
  });

  test("downloads the theme's folder, keeps it in a link, and opens it on GitHub", async ({ page }) => {
    await load(page, "/make-a-theme/");
    await page.getByLabel("Your name").fill("Someone");
    await page.getByLabel("What it is, in a sentence").fill("Mix, a little redder.");
    await colour(page, "accent").fill("#ff2040");

    const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Download" }).click()]);
    expect(download.suggestedFilename()).toBe("mix-remix.zip");
    const bytes = readFileSync(await download.path());
    // Its local header, the file, the central directory and the end record.
    expect(bytes.readUInt32LE(0)).toBe(0x04034b50);
    const [time, date, crc, size, nameLength] = [bytes.readUInt16LE(10), bytes.readUInt16LE(12), bytes.readUInt32LE(14), bytes.readUInt32LE(18), bytes.readUInt16LE(26)];
    expect(bytes.subarray(30, 30 + nameLength).toString()).toBe("mix-remix/theme.json");
    const data = bytes.subarray(30 + nameLength, 30 + nameLength + size);
    expect(crc32(data)).toBe(crc);
    expect(date >> 9).toBe(new Date().getFullYear() - 1980);
    expect(time).not.toBe(0);
    const end = bytes.length - 22;
    expect(bytes.readUInt32LE(end)).toBe(0x06054b50);
    const central = bytes.readUInt32LE(end + 16);
    expect(central).toBe(30 + nameLength + size);
    expect(bytes.readUInt32LE(central)).toBe(0x02014b50);
    expect(bytes.readUInt32LE(central + 16)).toBe(crc);
    expect([bytes.readUInt16LE(central + 12), bytes.readUInt16LE(central + 14)]).toEqual([time, date]);
    const json = JSON.parse(data.toString("utf8"));
    expect(json).toMatchObject({ id: "mix-remix", name: "Mix remix", version: "1.0.0", author: "Someone", license: "MIT OR GPL-3.0-only", scheme: "dark", files: ["theme.json"] });
    expect(json.colors.accent).toBe("#ff2040");

    // The marketplace takes it once every pair reads.
    await fixAll(page);
    const github = page.getByRole("link", { name: "Open its file on GitHub" });
    await expect(github).toHaveAttribute("href", /^https:\/\/github\.com\/fzn0x\/mixmusic\/new\/main\/community\/themes\?filename=mix-remix%2Ftheme\.json&value=/);

    await page.getByRole("button", { name: "Copy link" }).click();
    await expect(page).toHaveURL(/#t=[A-Za-z0-9_-]+$/);
    const url = page.url();
    await page.goto("about:blank");
    await page.goto(url);
    await expect(page.getByLabel("Your name")).toHaveValue("Someone");
    await expect(colour(page, "accent")).toHaveValue("#ff2040");
    await expect(page.getByLabel("Id, its folder's name")).toHaveValue("mix-remix");
  });
});
