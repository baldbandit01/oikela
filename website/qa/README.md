# Oikela implementation and QA record

These historical results describe the earlier website build. A subsequent Chromium run stopped at a Greek font-loading check. Reproduce the full suite before claiming current browser qualification. The Go platform and infrastructure are outside the website build. The [documentation index](../../docs/README.md) links the website and brand guides. The brand library is the source for the website and is independently usable by future Oikela interfaces. The site assembles with the Python standard library. Browser and SVG-rendering tools are local development dependencies.

## Visual acceptance

- [Logo comparison](../../brand/qa/logo-comparison.png) and [actual-size proof](../../brand/qa/logo-sizes.png). The reference, vector and 50% overlay were examined side by side. The editable master follows the four unequal contours, orientation and offset dot. The fresh curves smooth the raster edges, with small differences at the tapered tips. Approved flat colors replace the original shading. The 16 px favicon uses a light single-color mark on a Lagoon tile. The [visual guide](../../brand/preview.html) was rendered with its actual generated assets and local fonts in both themes.
- [Landing page comparison](site-comparison.webp). The implementation keeps the left-hand editorial hero with a right-hand layered sunrise and translucent curves, the unboxed principle columns, capability tiles, a flowing portability section and the name-origin row. The [raster artwork master](../artwork/ridges.png) is an original landscape with different ridge shapes and more photographic detail. The public site has a wider, taller composition, room for readable labels and the development status, and a footer. Community and external source links are pending confirmed public destinations.
- [Light viewport sheet](viewports-light.webp) and [dark viewport sheet](viewports-dark.webp). All fourteen page captures were visually reviewed. On mobile the artwork follows the message and CTA, the principles stack, and the capabilities use two rows. Dark mode uses the contextual logo, lighter heading accents, muted tile colors and a subdued landscape. [Individual full-page and viewport captures](screenshots/) preserve detail.

## Executed checks

- Playwright and Chromium across seven viewport sizes from 320×568 to 1920×1080 in both themes. Checked local font loading, logo theme selection, reduced motion, keyboard skip and CTA activation, visible focus, anchor navigation, no layout overflow, zero unexpected requests/errors, custom 404 recovery, metadata assets and local security headers. [Browser results](browser-results.txt).
- axe-core WCAG 2.x A/AA checks returned zero violations in all fourteen runs. The [token contrast report](../../brand/qa/contrast.md) records the actual light/dark ratios for common text, actions, focus and icons. Artwork transitions and soft surfaces were visually inspected in context.
- Verified original references against archive hashes. Checked exported dimensions, transparent PNG alpha, all three ICO resolutions, the asset manifest, and SVGs for embedded images or external resources. Validated both archive structures and CRCs.
- Corrected a mobile sentence break, the name-origin row, and instability during the first body font swap. Both display and body fonts are preloaded in the final checks.
- `go test ./...` and `git diff --check` passed.

## Scope of verification

The final loopback run transferred 118,080–171,950 response-body bytes across 19 requests per page. LCP ranged from 64–136 ms with no observed layout shifts in that run. These are local development measurements. Browser QA was limited to Chromium on Linux with emulated viewports. Safari, Firefox, physical devices and screen-reader behavior remain unverified. Cloudflare routing, custom-domain redirects, TLS, live headers and public social previews require a deployed environment. Formal logo clearance and a public license for the project's assets and code remain owner decisions.

See the [site README](../README.md) for local preview, packaging and Direct Upload, and the [brand guide](../../brand/README.md) for exact export commands and usage.
