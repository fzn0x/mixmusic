import { readFileSync } from "node:fs";
import { expect, load, test } from "./page.js";

// Make a theme in the browser (#1634): it starts from Mix, draws what one
// types at once, measures the pairs and fixes one under 4.5:1, and gives the
// theme as a zip, a link and a file to propose on GitHub.
const colour = (page, key) => page.getByLabel(key, { exact: true });
const status = (page) => page.locator("[data-make-contrast-status]");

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

  test("starts from another theme", async ({ page }) => {
    await load(page, "/make-a-theme/");
    await page.getByLabel("A theme").selectOption("dracula");
    await expect(colour(page, "bg")).toHaveValue("#282a36");
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Dracula remix");
    await expect(page.getByLabel("Id, its folder's name")).toHaveValue("dracula-remix");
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
    expect(bytes.subarray(0, 2).toString()).toBe("PK");
    const text = bytes.toString("utf8");
    expect(text).toContain("mix-remix/theme.json");
    const json = JSON.parse(text.slice(text.indexOf("{"), text.lastIndexOf("}") + 1));
    expect(json).toMatchObject({ id: "mix-remix", name: "Mix remix", version: "1.0.0", author: "Someone", license: "MIT OR GPL-3.0-only", scheme: "dark", files: ["theme.json"] });
    expect(json.colors.accent).toBe("#ff2040");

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
