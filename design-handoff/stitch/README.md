# Oikela handoff for Google Stitch

Use [DESIGN.md](DESIGN.md) as the design-system input for a Stitch project. Supply [PRODUCT.md](PRODUCT.md) and [SCREENS.md](SCREENS.md) as companion context and use the appropriate logo from `assets/`. Use fictional data in prototypes. The initial prototype scope is proposed in SCREENS.md.

The design document uses YAML front matter and ordered Markdown sections from the [Google Labs DESIGN.md specification](https://github.com/google-labs-code/design.md/blob/main/docs/spec.md). Google's [Stitch design-system workflow](https://github.com/google-labs-code/stitch-skills/blob/main/plugins/stitch-design/skills/manage-design-system/SKILL.md) describes using DESIGN.md in a Stitch project.

## Logos

The package copies existing Oikela Brand System v1.0.0 exports byte for byte from `brand/dist/logos`, `brand/dist/png` and the 16 px favicon from `brand/dist/platform`.

| Artwork | Light surfaces | Dark surfaces | PNG availability |
|---|---|---|---|
| Horizontal | [Color SVG](assets/svg/horizontal-color.svg) | [Dark SVG](assets/svg/horizontal-dark.svg) | [Color 640 px](assets/png/horizontal-640.png), plus 320/960 px |
| Stacked | [Color SVG](assets/svg/stacked-color.svg) | [Dark SVG](assets/svg/stacked-dark.svg) | [Color 640 px](assets/png/stacked-640.png), plus 320/960 px |
| Horizontal with tagline | [Color SVG](assets/svg/horizontal-tagline-color.svg) | [Dark SVG](assets/svg/horizontal-tagline-dark.svg) | [Color 640 px](assets/png/horizontal-tagline-640.png), plus 320/960 px |
| Stacked with tagline | [Color SVG](assets/svg/stacked-tagline-color.svg) | [Dark SVG](assets/svg/stacked-tagline-dark.svg) | [Color 640 px](assets/png/stacked-tagline-640.png), plus 320/960 px |
| Symbol | [Color SVG](assets/svg/symbol-color.svg) | [Dark SVG](assets/svg/symbol-dark.svg) | [Color 128 px](assets/png/symbol-128.png), plus 16/24/32/48/64/256/512/1024 px and a separate [16 px favicon tile](assets/png/favicon-16.png) |
| Wordmark | [Color SVG](assets/svg/wordmark-color.svg) | [Dark SVG](assets/svg/wordmark-dark.svg) | [Color 640 px](assets/png/wordmark-640.png), plus 320/960 px |

All six arrangements also include the original Lagoon, black and reversed white SVGs. The production logo PNG set uses the standard color artwork. Use the contextual dark or reversed white SVGs for dark surfaces. The 16 px freestanding color export is included for inventory completeness. Use the favicon tile at that size.
