# Oikela licensing

Copyright © Josh Chapman for original project-owned material to the extent owned. Contributors retain rights in their own work. Third-party notices, licenses and exclusions take precedence for the materials they identify. No rights are claimed in material the project does not own. See [brand usage](../TRADEMARKS.md). No trademark rights are granted under the software licenses, including under AGPL section 7(e).

Project-authored documentation, including requirements, architecture, research prose and original technical diagrams, is under [CC BY 4.0](../LICENSES/CC-BY-4.0.txt). Credit the project and identified authors, preserve notices, link to the license and indicate changes. Separately reusable project-authored code examples are under [Apache-2.0](../LICENSES/Apache-2.0.txt). Excerpts from existing code keep that code’s license.

| Scope | Terms |
|---|---|
| Core, controller, agent, portal, first-party provider implementations, installer, lifecycle, application logic and project-owned engineering code unless specifically excepted | [AGPL-3.0-only](../LICENSE) |
| Embedded artwork in brand/dist/logos/horizontal-color.svg and horizontal-dark.svg, including the corresponding project-owned elements of brand/source/soft-spiral.svg and brand/source/wordmark.json and required editable sources | [AGPL-3.0-only](../LICENSE), including modification and redistribution. Trademark rights remain separate. |
| Functional tokens in brand/tokens.json and brand/dist/css/tokens.css, reusable functional UI components and owned functional icons in brand/source/icons.json and brand/dist/icons | [Apache-2.0](../LICENSES/Apache-2.0.txt) |
| Separable SDKs, public integration schemas and contracts, reusable client libraries and example providers | Apache-2.0. Mark these boundaries when introduced. |
| Website implementation code, including templates, CSS and build scripts | Apache-2.0. Separately authored marketing copy, illustrations and other original marketing content remain reserved where owned. |
| Other original identity artwork | Reserved to the extent owned, subject to the brand permissions and existing grants in shared elements. |
| Outfit, DM Sans and Noto Sans Greek subset | Preserve the [upstream font notices](../brand/dist/fonts/). The font files retain SIL OFL 1.1. See the artwork lineage below for the outlined lockups. |

New first-party commercial service software follows the [open-source commitment](product-constitution.md#open-source-continuity). Preserve license and attribution notices when redistributing source, generated assets and packaged software.

Both [contribution paths](../CONTRIBUTING.md#contributions-and-sign-off) preserve these terms, attribution, third-party obligations, trademarks and open-source continuity.

## Embedded artwork and generated copies

[The brand embed declaration](../brand/assets.go) includes exactly two logo SVGs, the functional token stylesheet, Outfit and DM Sans WOFF2 files and their OFL notices. The [enrollment bundle](../cmd/oikela/enroll.go) distributes these same brand files next to the application binary. The website build copies the two identical lockups and also bundles the Greek Noto Sans subset with its OFL notice.

- [Soft Spiral geometry](../brand/source/soft-spiral.svg), the lowercase wordmark's editable settings in [wordmark.json](../brand/source/wordmark.json) and the project-authored [generator](../brand/generate.py) reproduce the two lockups. The [palette](../brand/tokens.json) remains Apache-2.0. The generator draws the six letter outlines from the checked-in Outfit WOFF2 at weight 650 with tracking −29. DM Sans renders interface text and supplies the outlined tagline in other exports. Noto Sans supplies Greek website text.
- The outlined letters in the two SVGs are graphic output. Outfit and DM Sans font software distributed alongside them retain their own notices and OFL terms. [SIL OFL guidance on artwork and font bundling](https://openfontlicense.org/ofl-faq/)
- The website output includes copies or exports of shared artwork. Copies of the two approved lockups keep their AGPL-3.0-only terms. The same copyright grants continue to apply to shared elements where they appear in other exports. Additional identity artwork and marketing content retain their separate terms. Preserve the component terms with exported materials.
- The [asset inventory](../brand/dist/manifest.json) identifies generated SVGs, PNGs, platform artwork, social exports, tokens, icons and fonts. The [website art record](../website/qa/ARTWORK.md) identifies the generated landscape master and WebP derivatives. Archived concept boards, reference exports, and screenshots are provenance and QA records. Review them individually before redistribution. The component grants apply only to the identified material.

## Release delivery

The [release builder](releases.md#corresponding-source-and-notices) includes
the component terms, applicable font notices, Go and dependency notices,
and the corresponding source archive in both platform kits. The archive
also travels with the installed application for authenticated download
from the household portal and controller. Preserve access to the exact
source of each version in service, including after rollback. Review the
inventory and added dependencies before every distribution.

## Personal backup tool copy

The controller can save a household's own cached, unmodified Kopia 0.23.1
Linux AMD64 executable with the offline guide. The ZIP includes the
[upstream Apache 2.0 license](../internal/backup/kopia-LICENSE.txt) from the
[pinned Kopia release](https://github.com/kopia/kopia/releases/tag/v0.23.1).
The controller checks the executable against the pinned SHA-256 before
copying it. Oikela release archives do not include this Kopia executable.
Recheck the upstream license, notices, size and digest when updating Kopia.
