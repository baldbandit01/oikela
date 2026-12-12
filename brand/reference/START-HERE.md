# Oikela | Brand production brief
**Version 1.0 · 26 November 2026 · approved creative direction / production pending**

This is the canonical handoff for the existing brand-production Work chat. Use the included images directly, not a recreation from memory. The task is production, not further concept exploration. No new naming, palette, typography or logo selection is required.

## 1. Decision record

| Attribute | Approved direction |
|---|---|
| Project | Oikela; lowercase `oikela` wordmark |
| Pronunciation | OY-keh-lah (chosen brand pronunciation) |
| Tagline | Your digital life. Effortlessly yours. |
| Category | Open-source personal digital ecosystem |
| Promise | Effortless digital ownership |
| Primary domain | oikela.org (registered) |
| Secondary domain | oikela.app (registered; initially redirect to .org) |
| Personal deployment | Example household — powered by Oikela; distinct identity |
| Visual direction | Organic Clarity: warmth of A, calm clarity of B, expressive fun of C |
| Typeface | Outfit for display/headings/wordmark; DM Sans for body/UI |
| Logo | Living Gather — Soft Spiral, third concept in final board |
| Landing page | Original brand/landing-page board; content direction approved |
| Clearance | User reports USPTO, WIPO, TMview name searches clear; logo clearance deferred by explicit user decision; no formal legal assurance |
| Development | Forgejo repo created; GitLab and Docker Hub namespaces secured; project in development |

## 2. Source hierarchy — READ BEFORE DRAWING

1. `references/05-AUTHORITATIVE-soft-spiral-mark.png` is the exact selected mark cropped from `04-final-living-gather-board.png`. This is the geometry reference. Four unequal curved organic elements (top teal, left eucalyptus, lower lavender, right honey), with deep lagoon center dot and flowing white negative space. Preserve its orientation, unequal proportions, curvature, center, and overall silhouette. Do not substitute a flower, evenly spaced pinwheel or earlier Gather mark. Do not make it perfectly rotationally symmetric. Crop includes the concept-board background; it is not a transparent production asset.
2. `references/06-soft-spiral-concept-context.png` and `04-final-living-gather-board.png` confirm which concept was chosen: **third column, Soft Spiral**. The header, logo-usage examples and construction diagram in this board show an older Gather symbol and are NOT authoritative for geometry. Labels claiming small-size performance or uniqueness are concept claims, not verified tests.
3. `references/01-brand-and-landing-page.png` and `07-landing-page-detail.png` are authoritative for the overall visual feel and landing-page composition. Replace the old Gather symbol everywhere with the selected Soft Spiral. The original board says Inter; this is superseded by DM Sans. Its displayed palette is superseded by the exact tokens below. The generated image is not a literal implementation spec or a source of exact font outlines.
4. `02-initial-logo-concepts.png` and `03-gather-bloom-exploration.png` are historical context only. Gather's compactness and Bloom's playfulness informed the final direction. Do not use these marks as final logos.
5. Open circular marks were rejected because they occupy crowded visual territory. The third-party comparison images are kept with the design provenance records. Use the selected Soft Spiral geometry.
6. `Product-discovery-draft-original.md` is the original product vision, retained unchanged including its historical terminology. It governs product claims and principles, not logo geometry.

If an image is unavailable to the receiving environment, request that exact file from the user rather than inventing a replacement. The user explicitly wants no ambiguity and no restart of creative exploration.

## 3. Brand strategy and voice

Consumer-first brand that happens to be open source, not infrastructure software marketed to consumers as an afterthought. Calm, approachable, trustworthy, quietly capable, sophisticated but not serious, playful but not childish, human rather than technical. Warm without being wellness/therapy branding; clear without being enterprise/clinical. Empowerment instead of fear or anti-corporate rhetoric. Use everyday language, short sentences and active voice. No jargon in primary consumer copy. The underlying engineering may be complicated; the experience should not be. Ownership includes the ability to leave, change providers and choose infrastructure. Privacy is a benefit, not the sole promise.

Name inspired by Ancient Greek οἰκεῖος (oikeios): one's own, personal, familiar, belonging; Oikela is a coined adaptation, not a literal Greek translation. The user also likes its sound in relation to their Hawaiian family; do not claim a Hawaiian etymology or use cultural symbolism without further validation.

Core phrases: “Your digital life. Effortlessly yours.”; “Yours by design”; “Effortlessly simple”; “Open by nature”; “Connected. Never captive.”; “One life. Everything connected.”; “Individuality without fragmentation. Unity without conformity.” Use the last phrase as design rationale rather than mandatory marketing copy.

## 4. Exact color foundation

The approved combined palette below overrides hex labels or sampled pixels in generated boards. Preserve the distinction from a deployment's separate forest-green identity. Lagoon/teal anchor the brand; accents supply personality and capability differentiation, not an equal-weight rainbow.

| Token | Hex | Role |
|---|---|---|
| Deep Lagoon | #243F42 | identity, heading, dark anchor |
| Ocean Teal | #347F80 | interaction, brand accent |
| Soft Eucalyptus | #A9C4B5 | warmth, soft surfaces |
| Clay | #CC8D78 | expressive accent |
| Lavender | #A69ABB | expressive accent |
| Honey | #DEC080 | expressive accent |
| Sky | #91B8CB | expressive accent |
| Porcelain | #FCFBF8 | main light canvas |
| Linen | #F1EFE8 | warm neutral surface |
| Mist | #DFE8E5 | cool neutral surface |
| Ink | #202D32 | dark neutral/text |

The approved reference has subtle tonal gradients; preserve its visual character, but also create flat-color and single-color versions using clean vector paths. Do not derive definitive gradient stops from concept pixels. Proposed gradient stops, semantic colors, dark-mode mappings, accessible text/action colors, and spacing/type scales are production decisions to document and validate, not pre-approved values. Use measured contrast (WCAG 2.2 AA target); do not assume muted accent colors are suitable for text on white. Provide accessible darker companions when needed. Avoid color-only status communication.

## 5. Typography and visual language

Outfit for lowercase wordmark, headings, display and standout content; DM Sans for body, UI and long-form copy. Both open-source fonts; acquire from official sources and preserve applicable license notices, self-host on the site. Font files are not included in this reference bundle. Choose weights and optical spacing through testing; suggested starting points: Outfit 600–700 headings, DM Sans 400 body/500–600 controls. Wordmark should be optically spaced and converted to paths for portable logo SVGs, with editable source retained. Establish reusable size, leading, weight, spacing, radius and focus tokens. Icon family: consistent rounded strokes and soft rounded backgrounds, organic curve vocabulary derived from the mark, simple recognizable pictograms. No generic server/cloud/shield/terminal as brand mark. No trees or literal house. Avoid four bright symmetrical petals and open concentric circles. Do not pretend concept icons are a finished custom icon library. Illustrations can use layered flowing organic shapes, muted color accents and warm landscape imagery as in the original hero; source or create licensed production artwork, not a crop of the screenshot as the entire website.

## 6. Logo production requirements

Reconstruct the selected raster concept with editable SVG Bézier paths, clean closed contours, no embedded bitmap, no auto-traced noise. Preserve the selected shape rather than design a new one. Compare against reference at large size and test 16, 24, 32, 48, 64, 128 pixels. Validate center dot and negative spaces do not disappear; document minimum size and clear space from actual tests. Flat and tonal full color, single-color lagoon, black, white/reversed; dark/light placement; transparent exports. If tiny-size optical adjustments are necessary, identify them as a separate small-size variant, do not silently replace master geometry. Present proof sheet comparing original crop with vector candidate before calling geometry finalized. The user accepts future logo changes if clearance ever requires them, but does not want more logo ideation now.

## 7. Brand production deliverables

Suggested layout (not a mandate to split Git repositories):

- `brand/source/`: editable SVG masters and construction notes; wordmark source and outlined version.
- `brand/logos/`: symbol alone, wordmark alone, horizontal and stacked lockups, both with/without tagline where sensible. Full-color tonal and flat, monochrome lagoon/black, reversed white. SVG and transparent PNG. PNG symbol sizes 16/24/32/48/64/128/256/512/1024; lockups in useful widths (e.g. 320/640/1280/2560) retaining aspect ratio. Never stretch.
- `brand/icons/`: favicon.svg, favicon.ico (16/32/48), PNG 16/32, Apple touch 180, app icons 192/512, maskable 192/512 with safe area, profile avatars, light/dark examples. Validate at target sizes. App icons are assets, not a claim of published apps.
- `brand/social/`: 1200×630 Open Graph/repository share card, square avatar, adaptable banner masters; verify actual target crops before finalizing platform-specific exports. Use actual project links only if verified.
- `brand/tokens/`: CSS variables and structured JSON; include primitive and semantic colors, type, spacing, radius, focus, theme mappings. Document contrast checks and design intent.
- `brand/guidelines/`: practical visual identity guide including logo lockups, usage/misuse, clear space, minimum sizes, palette, accessible pairings, typography, icons, imagery and voice. Include original-vs-vector proof and light/dark/small-size tests.
- `brand/README.md` and manifest: file paths, dimensions, formats, roles, theme variants, source/license notes, version and export instructions. Include ZIP of complete assets. No claim of trademark clearance or production validation without evidence.

## 8. Website: approved direction and copy

The first site is a substantial static introduction, not a generic coming-soon page. Follow `07-landing-page-detail.png` for the airy cream hero, large left-aligned two-line headline, restrained rounded buttons, layered translucent organic shapes and warm landscape on the right, three principle columns, capability icons, flowing colored sections and name-origin footer. Adapt responsive layout rather than simply shrinking the desktop image. Use the approved Soft Spiral, Outfit + DM Sans, exact palette, and accessible accent alternatives. No fabricated product screenshots or download buttons. The capability icons represent vision, not released functionality.

**Header:** oikela; The Vision; About; Community (only if destination exists); Get involved (only when a working destination is established). Original board contains GitHub links; user has Forgejo repository and GitHub namespace not confirmed. Do not invent GitHub URLs. Use real supplied public repo URL or a local vision/about anchor until known.

**Hero:** An open-source project in development (small status line, not a generic coming-soon wall).

# Your digital life.
# Effortlessly yours.

Your photos. Your files. Your memories. Your people. Everything that makes up your digital life should belong to you.

We're building an ecosystem that makes that possible, without making you a systems administrator.

Primary action: Explore the vision (or verified project contribution link). Secondary action: Read the vision. Avoid duplicate actions if both lead to the same place.

**Principles:** Ownership shouldn't be complicated.

- Yours by design — Your data. Your choices. Your control.
- Effortlessly simple — Technology that takes care of itself.
- Open by nature — Independent projects. Working together.

**Capability section:** One life. Everything connected.

Photos · Files · Calendar · People · Notes · Recipes · Media · And more.

We're not reinventing the applications you love. We're building the ecosystem that makes them work together.

**Portability section:** Connected. Never captive.

At home, hosted, or somewhere in between. Choose where your digital life lives. Change your mind whenever you want.

Frame this as the intended future experience, not current supported deployment functionality.

**Name origin:** Why Oikela? οἰκεῖος — One's own. Personal. Familiar. Belonging. Because your digital life should feel like yours.

**Footer:** Oikela Project · Open source. Personally owned. Include verified source/license links if available. No invented legal entity, license selection, social handles or contact details.

## 9. Website delivery and deployment

Separate deployable static website package (suggested repo `oikela-website`, not yet confirmed). Cloudflare Pages or equivalent static Cloudflare deployment with documented direct upload or CI from user's Forgejo workflow; no assumption of native Forgejo integration. HTML/CSS and minimal/no JS, no database/CMS/auth/framework required. Mobile-first, responsive, keyboard navigation, visible focus, semantic headings, skip link, reduced-motion support, appropriate alt text, contrast checks, light/dark following system preference. Self-host fonts and icons; no third-party analytics, cookies, tracking pixels or external runtime font requests. Include title/description/canonical URL, Open Graph metadata and image, sitemap, robots.txt, favicon, 404 page, suitable security headers and documented redirect configuration. Primary domain oikela.org; oikela.app initially redirects to .org over HTTPS (app is HSTS-preloaded). Don't expose private infrastructure. Do not actually alter DNS or deploy without user authorization. Provide build/run instructions, local preview, Cloudflare deployment procedure, DNS/HTTPS validation checklist, and verification results. Test mobile/tablet/desktop and both themes, links, asset loading, accessibility and absence of unexpected network requests. Keep vision copy honest about development status.

## 10. Definition of done and boundaries

Production Work chat should first confirm it can inspect every reference and specifically the authoritative crop. Then produce actual editable assets, proof sheet, guidelines, tokens and website separately. Deliver downloadable ZIPs and explicit QA/limitations. Do not replace references with text descriptions or hallucinate files. The current bundle is the canonical brief and original reference package only, not the completed brand assets or deployable site. Decisions not explicitly approved (gradient stops, precise geometry coordinates, semantic mappings, font weights, icon construction, repository URLs, licensing choices and deployment settings) must be recorded as implementation choices or open questions. Do not delay the brand build over deferred formal logo clearance.
