import { expect, load, test } from "./page.js";

// The Obtainium badge shows at the size its page gives it (#1466): a docs
// page sizes its images by their files (templates/docs/page.html), and the
// badge's is 564 by 168. Each test asks for `seen`, which answers for
// GitHub: /beta shows its badge once GitHub has a nightly.
const pages = [
  { name: "home", path: "/" },
  { name: "docs getting started", path: "/docs/getting-started/" },
  { name: "beta builds", path: "/beta/" },
];

for (const { name, path } of pages) {
  test(`the Obtainium badge of the ${name} page is 161 by 48`, async ({ page, seen }) => {
    await load(page, path);
    const badge = page.getByAltText("Get it on Obtainium");
    await badge.scrollIntoViewIfNeeded();
    const box = await badge.boundingBox();
    expect(Math.abs(box.width - 161), `it is ${box.width} wide`).toBeLessThanOrEqual(1);
    expect(Math.abs(box.height - 48), `it is ${box.height} high`).toBeLessThanOrEqual(1);
  });
}
