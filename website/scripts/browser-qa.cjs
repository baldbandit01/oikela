const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");
const { AxeBuilder } = require("@axe-core/playwright");

const base = new URL(process.argv[2]);
const destination = process.argv[3];
const sizes = [[1920,1080], [1440,900], [1280,800], [1024,768], [768,1024], [390,844], [320,568]];

async function run() {
  fs.mkdirSync(destination, { recursive: true });
  const browser = await chromium.launch();
  try {
    console.log(`Chromium ${browser.version()}`);
    for (const colorScheme of ["light", "dark"]) {
      for (const [width, height] of sizes) {
        const context = await browser.newContext({ viewport: { width, height }, colorScheme, reducedMotion: "reduce" });
        const page = await context.newPage();
        await page.addInitScript(() => {
          const metrics = { lcpMs: 0, cls: 0 };
          window.oikelaMetrics = metrics;
          new PerformanceObserver(entries => {
            metrics.lcpMs = entries.getEntries().at(-1).startTime;
          }).observe({ type: "largest-contentful-paint", buffered: true });
          new PerformanceObserver(entries => {
            for (const entry of entries.getEntries()) {
              if (!entry.hadRecentInput) metrics.cls += entry.value;
            }
          }).observe({ type: "layout-shift", buffered: true });
        });
        const failures = [];
        const payloads = new Map();
        page.on("console", message => {
          if (["error", "warning"].includes(message.type())) failures.push(message.text());
        });
        page.on("pageerror", error => failures.push(error.message));
        page.on("requestfailed", request => failures.push(request.url()));
        page.on("request", request => {
          if (new URL(request.url()).origin !== base.origin) failures.push(request.url());
        });
        page.on("response", response => {
          if (!response.ok()) failures.push(`${response.status()} ${response.url()}`);
        });
        page.on("requestfinished", async request => {
          const sizes = await request.sizes();
          payloads.set(request.url(), sizes.responseBodySize);
        });

        const response = await page.goto(base.href, { waitUntil: "networkidle" });
        assert.equal(response.status(), 200);
        assert.match(response.headers()["content-security-policy"], /default-src 'none'/);
        assert.equal(await page.locator("h1").count(), 1);
        assert(await page.evaluate(async () => {
          await document.fonts.ready;
          const families = [...document.fonts].filter(font => font.status === "loaded").map(font => font.family);
          return families.includes("Outfit") && families.includes("DM Sans") && families.includes("Noto Sans Greek") &&
            [...document.images].every(image => image.complete && image.naturalWidth > 0) &&
            document.documentElement.scrollWidth === window.innerWidth &&
            getComputedStyle(document.querySelector(".button")).transitionDuration === "0s";
        }));
        assert.match(await page.locator(".brand img").evaluate(img => img.currentSrc), new RegExp(`horizontal-${colorScheme === "dark" ? "dark" : "color"}\\.svg$`));

        const tags = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
        const { violations } = await new AxeBuilder({ page }).withTags(tags).analyze();
        assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes.map(node => node.target)]), []);
        assert.deepEqual(failures, []);

        const metrics = await page.evaluate(() => window.oikelaMetrics);
        await page.screenshot({ path: path.join(destination, `${width}-${colorScheme}.png`), fullPage: true });
        if ([1440, 390].includes(width)) {
          await page.screenshot({ path: path.join(destination, `${width}-${colorScheme}-viewport.png`) });
        }
        await page.keyboard.press("Tab");
        assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), "Skip to content");
        const focus = await page.locator(".skip").evaluate(element => getComputedStyle(element).outlineWidth);
        assert.equal(focus, "3px");
        await page.keyboard.press("Enter");
        await page.waitForURL(url => url.hash === "#main");
        assert.equal(await page.evaluate(() => document.activeElement.id), "main");
        await page.keyboard.press("Tab");
        assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), "Read the Vision");
        await page.keyboard.press("Enter");
        await page.waitForURL(url => url.hash === "#vision");
        for (const [label, hash] of [["The Vision", "#vision"], ["About", "#about"], ["Back to top", "#top"], ["Read the Vision", "#vision"]]) {
          await page.getByRole("link", { name: label, exact: true }).click();
          await page.waitForURL(url => url.hash === hash);
          assert(await page.locator(hash).count());
        }
        console.log(`${width}×${height} ${colorScheme} · ${payloads.size} responses · ${[...payloads.values()].reduce((sum, bytes) => sum + bytes, 0)} body bytes · LCP ${Math.round(metrics.lcpMs)}ms · layout shift sum ${metrics.cls.toFixed(3)} · zero axe violations`);
        await context.close();
      }
    }
    const missing = await browser.newPage();
    assert.equal((await missing.goto(new URL("/unknown-page", base).href)).status(), 404);
    await missing.getByRole("link", { name: "Back to Oikela" }).click();
    assert.equal(missing.url(), base.href);
    for (const [route, type] of [
      ["/assets/favicon.svg", "image/svg+xml"], ["/assets/favicon.ico", "image/"],
      ["/assets/apple-touch-icon.png", "image/png"], ["/assets/share.png", "image/png"],
      ["/robots.txt", "text/plain"], ["/sitemap.xml", "xml"],
    ]) {
      const response = await missing.request.get(new URL(route, base).href);
      assert.equal(response.status(), 200);
      assert(response.headers()["content-type"].includes(type));
    }
    console.log("404 return link and metadata assets passed");
  } finally {
    await browser.close();
  }
}

run().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
