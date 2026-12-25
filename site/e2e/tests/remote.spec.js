// The page a phone controls MixMusic from (#560), which the app serves itself:
// internal/phoneremote/page. It isn't part of the site, and is checked here for
// the browsers and axe, against a server that does the computer's part.
import { readFile } from "node:fs/promises";
import http from "node:http";
import AxeBuilder from "@axe-core/playwright";
import { expect, test as base } from "@playwright/test";

const files = {
  "/": ["index.html", "text/html"],
  "/app.js": ["app.js", "text/javascript"],
  "/app.css": ["app.css", "text/css"],
  "/icon.svg": ["icon.svg", "image/svg+xml"],
};

// What the app gives: the colors of its first theme, and its English words.
const look = {
  computer: "Desk",
  lang: "en",
  dir: "ltr",
  colors: { bg: "#000000", raised: "#181818", text: "#ffffff", muted: "#a3a3a3", accent: "#00bde3", "on-accent": "#000000", border: "#ffffff" },
  words: {
    title: "Desk · MixMusic", introCode: "Pair this phone with Desk to see what plays there.", name: "Name this phone", getCode: "get a code",
    connecting: "Connecting to Desk…", offline: "Desk doesn't answer.", nothing: "Nothing plays on Desk.",
    play: "Play", pause: "Pause", next: "Next", previous: "Previous", shuffle: "Shuffle", repeatOff: "Repeat: off", repeatAll: "Repeat: all",
    repeatOne: "Repeat: one", mute: "Mute", unmute: "Unmute", volume: "Volume", seek: "Seek", upNext: "Next on Desk", clear: "clear",
    clearLabel: "Clear the queue on Desk", remove: "Remove {title} from the queue", moveUp: "Move {title} up", moveDown: "Move {title} down",
    moved: "{title} moved to place {place} of {total}", seekAt: "{at} of {total}", search: "Search music", songs: "Songs",
    playNext: "Play {title} next", addToQueue: "Add {title} to the queue", searching: "Searching…", noResults: "Nothing found.",
  },
};

const song = (title) => ({ entry: `id-${title}`, title, artists: ["Ana Testwood"], album: "Tide tables" });

// test has `desk`, a computer that plays the first of four songs and does what
// the page asks. While music plays MixMusic tells its state several times a
// second, so this one does all along.
const test = base.extend({
  desk: async ({}, use) => {
    const desk = {
      state: { playing: true, positionMs: 80_000, durationMs: 225_000, volume: 0.8, track: song("Harbour"), next: ["Late Nights", "Low Water", "$& Home"].map(song) },
      tell: () => streams.forEach((res) => res.write(`event: state\ndata: ${JSON.stringify(desk.state)}\n\n`)),
      asked: [], // the commands that came
      // hush ends the streams of states, and answers for them with status
      // until it's 0.
      hush: (status) => {
        desk.cut = status;
        streams.forEach((res) => res.end());
      },
    };
    const streams = new Set();
    const at = (entry) => desk.state.next.findIndex((t) => t.entry === entry);
    const commands = {
      move: ({ entry, to }) => {
        const place = at(to); // the one that had it moves along
        desk.state.next.splice(place, 0, ...desk.state.next.splice(at(entry), 1));
      },
      remove: ({ entry }) => (desk.state.next = desk.state.next.filter((t) => t.entry !== entry)),
      playEntry: ({ entry }) => ([desk.state.track] = desk.state.next.splice(0, at(entry) + 1).slice(-1)),
      clear: () => (desk.state.next = []),
      seek: ({ positionMs }) => (desk.state.positionMs = positionMs),
    };
    const server = http.createServer(async (req, res) => {
      const { pathname } = new URL(req.url, "http://desk");
      if (files[pathname]) {
        const [name, type] = files[pathname];
        res.setHeader("Content-Type", `${type}; charset=utf-8`);
        res.end(await readFile(new URL(`../../../internal/phoneremote/page/${name}`, import.meta.url)));
        return;
      }
      let body = "";
      for await (const part of req) body += part;
      if (pathname === "/api/look") res.end(JSON.stringify(look));
      else if (pathname === "/api/events" && desk.cut) res.writeHead(desk.cut).end();
      else if (pathname === "/api/events") {
        res.setHeader("Content-Type", "text/event-stream");
        streams.add(res);
        res.on("close", () => streams.delete(res));
        desk.tell();
      } else if (pathname === "/api/command") {
        const c = JSON.parse(body);
        desk.asked.push(c.op);
        if (desk.busy) res.writeHead(429);
        else commands[c.op]?.(c);
        res.end("{}"); // and the next beat shows it
      } else if (pathname === "/api/search") res.end(JSON.stringify({ results: [{ kind: "song", id: "1", title: "Late Nights", artists: ["Ana Testwood"] }] }));
      else res.writeHead(404).end();
    });
    await new Promise((up) => server.listen(0, "127.0.0.1", up));
    desk.url = `http://127.0.0.1:${server.address().port}/`;
    const beat = setInterval(() => desk.tell(), 200);
    await use(desk);
    clearInterval(beat);
    server.closeAllConnections();
    server.close();
  },
});

const open = async (page, desk) => {
  await page.addInitScript(() => localStorage.setItem("mixmusic-token", "a-token"));
  await page.goto(desk.url);
  await expect(page.locator("#queue li")).toHaveCount(desk.state.next.length);
};

const violations = async (page) => {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"]).analyze();
  return violations.map((v) => `${v.id} (${v.impact}): ${v.help}\n    ${v.nodes.map((n) => n.target.join(" ")).join("\n    ")}`);
};

test("has no accessibility violations", async ({ page, desk }) => {
  await page.goto(desk.url);
  await expect(page.getByLabel("Name this phone")).toBeFocused();
  expect(await violations(page), "to pair").toEqual([]);
  await open(page, desk);
  await page.getByPlaceholder("Search music").fill("nights");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("button", { name: "Play Late Nights next" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Add Late Nights to the queue" })).toBeVisible();
  expect(await violations(page), "paired").toEqual([]);
});

test("the queue keeps its rows and the focus as the state comes", async ({ page, desk }) => {
  await open(page, desk);
  const button = (name) => page.getByRole("button", { name, exact: true });
  const titles = page.locator("#queue .line span:first-child");

  await page.locator("#queue li").first().evaluate((li) => (li.first = true));
  await button("Remove Low Water from the queue").focus();
  await page.waitForTimeout(700);
  await expect(button("Remove Low Water from the queue")).toBeFocused();
  expect(await page.locator("#queue li").first().evaluate((li) => li.first), "the first row is the one it was").toBe(true);

  // At the top there is no moving up, but the button keeps the focus.
  await button("Move $& Home up").press("Enter");
  await expect(titles).toHaveText(["Late Nights", "$& Home", "Low Water"]);
  await expect(button("Move $& Home up")).toBeFocused();
  await expect(button("Move $& Home up")).toHaveAttribute("title", "Move $& Home up");
  await expect(page.locator("#said")).toHaveText("$& Home moved to place 2 of 3");
  await button("Move $& Home up").press("Enter");
  await expect(titles).toHaveText(["$& Home", "Late Nights", "Low Water"]);
  await expect(button("Move $& Home up")).toBeFocused();
  await expect(button("Move $& Home up")).toHaveAttribute("aria-disabled", "true");
  await expect(button("Move Low Water down")).toHaveAttribute("aria-disabled", "true");
  await expect(button("Move Late Nights up")).toHaveAttribute("aria-disabled", "false");
  await expect(page.locator("#said")).toHaveText("$& Home moved to place 1 of 3");
  await button("Move $& Home up").press("Enter");
  await expect(page.locator("#said")).toHaveText("");
  await button("Move $& Home down").press("Enter");
  await expect(titles).toHaveText(["Late Nights", "$& Home", "Low Water"]);
  await expect(button("Move $& Home down")).toBeFocused();

  // A track that leaves hands the focus to the next one.
  await button("Remove Late Nights from the queue").click();
  await expect(button("Remove $& Home from the queue")).toBeFocused();
  // A song that ends takes the first row, under whoever reads it.
  desk.state.track = desk.state.next.shift();
  await expect(titles).toHaveText(["Low Water"]);
  await expect(button("Remove Low Water from the queue")).toBeFocused();
  await button("Clear the queue on Desk").click();
  await expect(titles).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Next on Desk" })).toBeFocused();
});

test("quick presses each move the track, and a move the computer refuses isn't told", async ({ page, desk }) => {
  desk.state.next = ["One", "Two", "Three", "Four", "Five"].map(song);
  await open(page, desk);
  const titles = page.locator("#queue .line span:first-child");
  const up = page.getByRole("button", { name: "Move Five up" });
  await up.focus();
  for (let i = 0; i < 3; i++) await page.keyboard.press("Enter");
  await expect(titles).toHaveText(["One", "Five", "Two", "Three", "Four"]);
  await expect(page.locator("#said")).toHaveText("Five moved to place 2 of 5");
  await expect(up).toBeFocused();

  desk.busy = true;
  const refused = page.waitForResponse("**/api/command");
  await page.keyboard.press("Enter");
  expect((await refused).status()).toBe(429);
  desk.busy = false;
  desk.state.track = desk.state.next.shift();
  await expect(titles).toHaveText(["Five", "Two", "Three", "Four"]);
  await expect(page.locator("#said")).toHaveText("");

  // Enter held on Remove removes one track, not all that come under it.
  await page.getByRole("button", { name: "Remove Five" }).focus();
  for (let i = 0; i < 12; i++) {
    await page.keyboard.down("Enter");
    await page.waitForTimeout(60);
  }
  await page.keyboard.up("Enter");
  await expect(titles).toHaveText(["Two", "Three", "Four"]);
});

test("moves that wait go once no state comes, and once the phone is removed", async ({ page, desk }) => {
  desk.state.next = ["One", "Two", "Three", "Four"].map(song);
  await open(page, desk);
  desk.hush(503);
  const up = page.getByRole("button", { name: "Move Four up" });
  await up.focus();
  for (let i = 0; i < 3; i++) await page.keyboard.press("Enter");
  await page.waitForTimeout(2300);
  expect(desk.asked).toEqual(["move"]);
  expect(desk.state.next.map((t) => t.title)).toEqual(["One", "Two", "Four", "Three"]);

  desk.hush(0);
  await expect(page.locator("#queue .line span:first-child")).toHaveText(["One", "Two", "Four", "Three"], { timeout: 10_000 });
  await up.focus();
  desk.asked = [];
  desk.hush(401);
  for (let i = 0; i < 3; i++) await page.keyboard.press("Enter");
  const name = page.locator("#name");
  await expect(name).toBeVisible({ timeout: 10_000 });
  await name.fill("My phone");
  await page.waitForTimeout(2300);
  await expect(name).toHaveValue("My phone");
  expect(desk.asked).toEqual(["move"]);
});

test("the page stays where it is as songs end, and as the queue is replaced", async ({ page, desk }) => {
  await page.setViewportSize({ width: 390, height: 560 });
  desk.state.next = Array.from({ length: 20 }, (_, i) => song(`Song ${i + 1}`));
  await open(page, desk);
  const rows = page.locator("#queue li");
  await page.getByRole("button", { name: "Song 1 Ana Testwood" }).click();
  await expect(rows).toHaveCount(19);
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  desk.state.track = desk.state.next.shift();
  await expect(rows).toHaveCount(18);
  await expect(page.getByRole("button", { name: "Song 3 Ana Testwood" })).toBeFocused();
  expect(await page.evaluate(() => scrollY)).toBe(0);
  desk.state.next = Array.from({ length: 30 }, (_, i) => song(`Other ${i + 1}`));
  await expect(rows).toHaveCount(30);
  await expect(page.getByRole("button", { name: "Other 1 Ana Testwood" })).toBeFocused();
  desk.state.next = [];
  await expect(rows).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Next on Desk" })).toBeFocused();
  expect(await page.evaluate(() => scrollY)).toBe(0);
});

test("the seek slider says where the song is, and not again each second", async ({ page, desk }) => {
  await open(page, desk);
  const seek = page.getByRole("slider", { name: "Seek" });
  await expect(seek).toHaveAttribute("aria-valuetext", /^1:2\d of 3:45$/);
  desk.state.positionMs = 100_000;
  await expect(seek).toHaveAttribute("aria-valuetext", /^1:4\d of 3:45$/);
  await seek.focus();
  const said = await seek.getAttribute("aria-valuetext");
  desk.state.positionMs = 140_000;
  await expect(page.locator("#at")).toHaveText(/^2:2\d$/);
  expect(await seek.getAttribute("aria-valuetext"), "with the focus, as the song plays on").toBe(said);
  await seek.press("ArrowRight");
  await expect(seek).toHaveAttribute("aria-valuetext", /^2:2\d of 3:45$/);
  desk.state = { ...desk.state, track: song("Tide"), positionMs: 0, durationMs: 62_000 };
  await expect(seek).toHaveAttribute("aria-valuetext", /^0:0\d of 1:02$/);
});
