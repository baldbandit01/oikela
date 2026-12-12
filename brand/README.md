# Oikela brand system

Version 1.0.0. Open [the visual guide](preview.html) for the production logos, icons, colors and theme samples. The [asset inventory](dist/manifest.json) identifies each export and its source. The [public website](../website/README.md) assembles the assets it uses from this package.

## Identity and voice

Oikela is an open-source personal digital ecosystem in development. Its mission is to make ownership of your digital life accessible to everyone. Independent apps should work together, and people should be able to choose where their data lives, change providers and leave with their data. Speak plainly about what people can do and distinguish plans from what has shipped. The voice is warm, calm and quietly capable. Lead with everyday experiences, such as bringing your photos and files together.

Write **Oikela** in prose and use **oikela** in the wordmark. OY-keh-lah is the intended pronunciation. The coined name draws on the Ancient Greek **οἰκεῖος**, associated with one's own, personal, familiar and belonging.

**Your digital life. Effortlessly yours.**

## Logo and placement

Living Gather — Soft Spiral uses four unequal forms surrounding the individual at its center. The editable [master](source/soft-spiral.svg) keeps the separate Bézier paths and central circle. [Wordmark source](source/wordmark.json) records the editable text, Outfit weight 650 and tracking. Released SVGs outline each character for predictable rendering. The SVGs use a flat palette. The dark contextual exports lift the teal and center dot and use a Porcelain wordmark.

| Situation | Asset |
|---|---|
| Default on light or neutral backgrounds | `horizontal-color.svg` |
| Narrow horizontal space for a mark with text underneath | `stacked-color.svg` |
| Room for the tagline | `horizontal-tagline-color.svg` or `stacked-tagline-color.svg` |
| Small surface with nearby project identification | `symbol-color.svg` or `symbol-dark.svg` |
| Wordmark-only placement | `wordmark-color.svg` or `wordmark-dark.svg` |
| Single-color reproduction | `-lagoon`, `-black` or `-white` variant |
| Platform tiles | `dist/platform/` favicon, standard icon or maskable icon |

Allow at least half the center dot's diameter of external clear space around the mark and lockup. This starting spacing rule is based on the proof sheets and the public header. For close crops, keep the open tips clear of nearby edges. The [size proof](qa/logo-sizes.png) supports 24 px as a practical minimum for the freestanding full-color mark. At 16 px use the high-contrast white-on-Lagoon favicon tile. The tested site header uses the horizontal lockup from 118 CSS px wide. Use at least 240 px wide for a tagline lockup and check tagline readability for the final placement. Leave the artwork's proportions and direction intact. Avoid mirrors, substitute colors, strokes, drop shadows and placing the mark over detailed imagery.

SVG is the default for screens and vector workflows. Use the transparent PNGs when SVG is unsupported. Lockup PNG widths are 320, 640 and 960 px. The platform application tiles are identity assets for future consumers. The maskable artwork fits inside the central 80%-diameter safe circle. Use square profile art and the banner and share masters as starting points for platform-specific crops. The share card is 1200×630. The repository header artwork is 1280×320.

## Organic Clarity

The [JSON source](tokens.json) provides primitive colors, semantic roles, type and layout values. The generated [CSS](dist/css/tokens.css) exposes `--oikela-*` variables. Serve the CSS with `../fonts/` relative to the CSS file. The default follows the system preference. A root or an individual subtree can set `data-theme="light"` or `data-theme="dark"`. An explicitly themed light subtree inside a dark root also resets its semantic variables.

Use Lagoon for identity, Ocean Teal for emphasis, and Porcelain, Linen and Mist for light surfaces. Eucalyptus is a secondary surface. Honey, Lavender, Clay and Sky are accents. Use semantic text, link, focus and status roles, including their dark mappings, for foregrounds. Reserve raw pastel values for surfaces or decoration. Selected, information, success, warning and error roles are paired with text or a recognizable icon in use. Use the [measured color pairs](qa/contrast.md) when composing additional surfaces. Recheck pairs after overrides.

| Role | Treatment |
|---|---|
| Display | Outfit 600, responsive display scale, tight leading |
| Page and section titles | Outfit 600, responsive title and section scales |
| Subheadings | Outfit 600, subheading scale |
| Body and supporting text | DM Sans 400, body or support scale, comfortable leading |
| Captions, navigation, labels | DM Sans at caption or label scale, medium or semibold for controls |
| Technical content | System monospace |

Use the spacing scale for layout rhythm, a fluid gutter for containers and dividers for grouped content. Primary actions use the pill radius and action tokens for default, hover, active and text. A secondary action can use the same dimensions with the link color and visible border. Use underlines for inline links and a three-pixel focus outline with separation from the control edge. Use explicit labels for form elements and readable status text paired with the state color. Favor elevated surfaces only when grouping or separation is helpful. Preserve contrast in disabled and selected states.

Capability and principle icons share a 24-unit viewBox, a 1.65-unit rounded stroke and consistent optical weight. Use decorative SVGs alongside visible labels. Supply an accessible name when an icon is the only label. The site uses the icons as masks so each theme can set its foreground. Use warm landscape imagery, layered natural forms and gentle transitions for expressive sections.

## Independent environments

Oikela can supply default tokens, assets and UI conventions while deployments choose their own identity. An independent reference deployment can keep its own distinct identity. Use **Example household — powered by Oikela** where attribution is appropriate. Future environment overrides can be layered on the semantic tokens and supply their own identity assets.

## Sources, licensing and maintenance

The implementation brief governs requirements. The archived [canonical handoff](reference/START-HERE.md) records decisions. The isolated Soft Spiral crop is the geometry reference, and the third concept on the final board supplies context. The landing detail establishes layout. Earlier Gather marks and concept-board font labels remain historical. The source images and original product draft are preserved in `reference/`. The separately attached brief matches the archive’s longer root copy. It expands implementation suggestions. Both standalone image attachments match the corresponding canonical reference files byte for byte. The explicit assignment supersedes it. The owner reports international name and logo screening before selection, superseding the earlier deferred status in the archived brief. No registration or legal opinion is asserted. See [component terms](../docs/licensing.md) and [brand usage](../TRADEMARKS.md).

Outfit, DM Sans and Noto Sans come from their respective [Google Fonts source directories](https://github.com/google/fonts/tree/main/ofl). Their individual SIL Open Font License notices are in `dist/fonts/`. Outfit and DM Sans are Latin WOFF2 subsets. DM Sans uses a fixed optical size of 14 with a variable weight axis. Noto Sans supplies the local Greek and Greek Extended subset for the name origin. The [embedded artwork inventory](../docs/licensing.md#embedded-artwork-and-generated-copies) identifies the editable inputs, outlined glyphs, font notices and generated copies.

Regenerate from the repository root with Python 3.10+ and Node 22+:

```sh
python3 -m venv /tmp/oikela-brand-venv
/tmp/oikela-brand-venv/bin/pip install -r brand/requirements.txt
npm install --prefix /tmp/oikela-brand-node --no-save @resvg/resvg-js@2.6.2
NODE_PATH=/tmp/oikela-brand-node/node_modules /tmp/oikela-brand-venv/bin/python brand/generate.py
```

Review changed distribution files, the overlay, small-size proof, icon preview and contrast report. Keep the editable masters and regenerated assets together. Update the manifest version when intentionally releasing a revised system. See the [website build and local validation guide](../website/README.md) for the separate Pages output and archive command.
