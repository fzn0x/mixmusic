import { expect, test } from "@playwright/test";
import worker from "../../worker.mjs";

// The F-Droid repository's addresses, as worker.mjs answers them on
// Cloudflare. GitHub and the site's files are made up here, and no browser
// opens, so one project runs these.
test.skip(() => test.info().project.name !== "chromium-desktop", "it needs no browser");

const site = "https://mixmusic.functionx.dev";
const github = "https://fzn0x.github.io/fdroid/repo";

// ask sends the Worker a request, and tells what it asked GitHub for, if it
// did, beside its answer.
const ask = async (path, { method = "GET", headers = {}, answer = new Response("a file") } = {}) => {
  const real = globalThis.fetch;
  let asked;
  globalThis.fetch = async (url, init) => {
    asked = { url, method: init.method, headers: Object.fromEntries(init.headers), redirect: init.redirect, cache: init.cache };
    return answer;
  };
  try {
    const env = { ASSETS: { fetch: async (request) => new Response(`the site's ${new URL(request.url).pathname}`) } };
    return { got: await worker.fetch(new Request(site + path, { method, headers }), env), asked };
  } finally {
    globalThis.fetch = real;
  }
};

test("a file of the repository is GitHub's, with what F-Droid compares", async () => {
  const headers = { "content-type": "application/java-archive", etag: '"1"', "content-length": "6", "strict-transport-security": "max-age=31556952", "x-served-by": "cache" };
  const { got, asked } = await ask("/fdroid/repo/entry.jar?a=b", {
    headers: { "if-none-match": '"0"', cookie: "a=b", "user-agent": "F-Droid" },
    answer: new Response("a file", { headers }),
  });
  expect(asked).toEqual({ url: `${github}/entry.jar`, method: "GET", headers: { "if-none-match": '"0"' }, redirect: "manual", cache: "no-store" });
  expect(got.status).toBe(200);
  expect(Object.fromEntries(got.headers)).toEqual({ "content-type": "application/java-archive", etag: '"1"', "content-length": "6" });
  expect(await got.text()).toBe("a file");
});

test("a download of an APK goes on where it broke off", async () => {
  const headers = { "content-range": "bytes 2-5/6", "content-length": "4" };
  const { got, asked } = await ask("/fdroid/repo/mixmusic-0.5.15-android.apk", {
    headers: { range: "bytes=2-", "if-range": '"1"' },
    answer: new Response("file", { status: 206, headers }),
  });
  expect(asked.headers).toEqual({ range: "bytes=2-", "if-range": '"1"' });
  expect(got.status).toBe(206);
  expect(got.headers.get("content-range")).toBe("bytes 2-5/6");
});

test("a file that GitHub compresses comes whole", async () => {
  const { asked } = await ask("/fdroid/repo/index-v2.json", { headers: { range: "bytes=2-" } });
  expect(asked.headers).toEqual({});
});

test("an unchanged file, a missing one and a look at one keep GitHub's answer", async () => {
  expect((await ask("/fdroid/repo/entry.jar", { answer: new Response(null, { status: 304 }) })).got.status).toBe(304);
  expect((await ask("/fdroid/repo/none", { answer: new Response("none", { status: 404 }) })).got.status).toBe(404);
  const { got, asked } = await ask("/fdroid/repo/entry.jar", { method: "HEAD", answer: new Response(null, { headers: { etag: '"1"' } }) });
  expect(asked.method).toBe("HEAD");
  expect(got.headers.get("etag")).toBe('"1"');
});

for (const path of ["/fdroid/repo", "/fdroid/repo/", "/fdroid/repo?fingerprint=3D6F"]) {
  test(`a browser that opens ${path} gets the page about it`, async () => {
    const { got, asked } = await ask(path);
    expect(asked).toBeUndefined();
    expect(got.status).toBe(302);
    expect(got.headers.get("location")).toBe(`${site}/fdroid/`);
  });
}

test("the repository only reads", async () => {
  const { got, asked } = await ask("/fdroid/repo/entry.jar", { method: "POST" });
  expect(asked).toBeUndefined();
  expect(got.status).toBe(405);
  expect(got.headers.get("allow")).toBe("GET, HEAD");
});

for (const path of ["/", "/fdroid/", "/fdroid/repository", "/none"]) {
  test(`${path} is the site's`, async () => {
    const { got, asked } = await ask(path);
    expect(asked).toBeUndefined();
    expect(await got.text()).toBe(`the site's ${path}`);
  });
}
