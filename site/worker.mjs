// The site's own code on Cloudflare: MixMusic's F-Droid repository at
// https://mixmusic.functionx.dev/fdroid/repo, which GitHub Pages holds
// (https://github.com/fzn0x/fdroid). F-Droid follows no redirects, so this
// asks GitHub for each file and passes its answer on as it comes. An APK is
// larger than a file of the site may be, and isn't cached here.
// wrangler.jsonc runs it for those addresses, and for those the site has no
// file for, which get the site's 404 page.
const source = "https://fzn0x.github.io";
const repository = "/fdroid/repo";

// What GitHub hears of a request, and the listener of the answer. GitHub's
// Strict-Transport-Security, which speaks for its own domain, stays out.
const asked = ["if-none-match", "if-modified-since"];
const told = [
  "accept-ranges",
  "access-control-allow-origin",
  "cache-control",
  "content-encoding",
  "content-length",
  "content-range",
  "content-type",
  "etag",
  "expires",
  "last-modified",
  "location",
  "vary",
];

const only = (headers, names) => new Headers(names.filter((name) => headers.has(name)).map((name) => [name, headers.get(name)]));

export default {
  async fetch(request, env) {
    const { pathname, origin } = new URL(request.url);
    if (pathname !== repository && !pathname.startsWith(`${repository}/`)) return env.ASSETS.fetch(request);
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response("Method not allowed\n", { status: 405, headers: { allow: "GET, HEAD" } });
    }
    // Whoever opens the repository's address in a browser gets the page
    // that tells how to add it (templates/fdroid.html).
    if (pathname === repository || pathname === `${repository}/`) return Response.redirect(`${origin}/fdroid/`, 302);
    // F-Droid goes on with a download that broke off. Only an APK's: the
    // Worker takes the other files compressed, and a part of one would be
    // counted in its compressed bytes.
    const names = pathname.endsWith(".apk") ? [...asked, "range", "if-range"] : asked;
    const answer = await fetch(source + pathname, {
      method: request.method,
      headers: only(request.headers, names),
      redirect: "manual",
      cache: "no-store",
    });
    return new Response(answer.body, { status: answer.status, headers: only(answer.headers, told) });
  },
};
