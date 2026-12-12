---
version: alpha
name: Oikela
description: Organic Clarity for a personal digital ecosystem
colors:
  primary: '#243F42'
  lagoon: '#243F42'
  teal: '#347F80'
  eucalyptus: '#A9C4B5'
  clay: '#CC8D78'
  lavender: '#A69ABB'
  honey: '#DEC080'
  sky: '#91B8CB'
  porcelain: '#FCFBF8'
  linen: '#F1EFE8'
  mist: '#DFE8E5'
  ink: '#202D32'
  light:
    page: '#FCFBF8'
    alternate: '#F1EFE8'
    surface: '#FFFFFF'
    text: '#202D32'
    muted: '#4E6262'
    heading: '#243F42'
    line: '#B9CBC5'
    action: '#243F42'
    action-text: '#FCFBF8'
    hover: '#315357'
    active: '#183437'
    link: '#26686A'
    focus: '#246C70'
    disabled: '#E3E7E4'
    disabled-text: '#4E6262'
    selected: '#DFE8E5'
    selected-text: '#243F42'
    info: '#365C72'
    success: '#305E45'
    warning: '#6C511A'
    error: '#903E35'
    inverse: '#243F42'
    inverse-text: '#FCFBF8'
    teal-text: '#246B6C'
    lavender-text: '#6C547B'
    icon-ink: '#243F42'
    photos: '#E6EDF0'
    files: '#F1EBDE'
    calendar: '#DFE8E5'
    people: '#E5EDE5'
    notes: '#F0E5E8'
    recipes: '#F4ECD9'
    media: '#E7EFE4'
    more: '#F2EEE1'
  dark:
    page: '#14272A'
    alternate: '#192E31'
    surface: '#20383B'
    text: '#EDF1EC'
    muted: '#B9CBC5'
    heading: '#F3F2EA'
    line: '#476063'
    action: '#A9C4B5'
    action-text: '#14272A'
    hover: '#BFD5C9'
    active: '#98B6A7'
    link: '#9CD4D2'
    focus: '#9CD4D2'
    disabled: '#293F42'
    disabled-text: '#B9CBC5'
    selected: '#315357'
    selected-text: '#EDF1EC'
    info: '#B4D9ED'
    success: '#B1D5BA'
    warning: '#EFCE8F'
    error: '#F0ACA3'
    inverse: '#FCFBF8'
    inverse-text: '#243F42'
    teal-text: '#9CD4D2'
    lavender-text: '#C9B9DF'
    icon-ink: '#E0ECE4'
    photos: '#283F4A'
    files: '#44402F'
    calendar: '#284648'
    people: '#30463D'
    notes: '#483943'
    recipes: '#463F30'
    media: '#30463D'
    more: '#403D31'
typography:
  display:
    fontFamily: Outfit
    fontWeight: 600
    lineHeight: 1.03
    letterSpacing: -0.035em
  title:
    fontFamily: Outfit
    fontWeight: 600
    lineHeight: 1.12
    letterSpacing: -0.025em
  section:
    fontFamily: Outfit
    fontWeight: 600
    lineHeight: 1.12
    letterSpacing: -0.025em
  subheading:
    fontFamily: Outfit
    fontWeight: 600
    lineHeight: 1.12
    letterSpacing: -0.025em
  body:
    fontFamily: DM Sans
    fontWeight: 400
    lineHeight: 1.55
    fontSize: 1rem
  support:
    fontFamily: DM Sans
    fontWeight: 400
    lineHeight: 1.55
    fontSize: 1.125rem
  caption:
    fontFamily: DM Sans
    fontWeight: 400
    lineHeight: 1.55
    fontSize: 0.875rem
  label:
    fontFamily: DM Sans
    fontWeight: 600
    lineHeight: 1.55
    fontSize: 0.9375rem
rounded:
  small: 0.5rem
  medium: 1rem
  large: 1.5rem
  pill: 999px
spacing:
  space-1: 0.25rem
  space-2: 0.5rem
  space-3: 0.75rem
  space-4: 1rem
  space-5: 1.5rem
  space-6: 2rem
  space-7: 3rem
  space-8: 4rem
  space-9: 6rem
motion:
  fast:
    duration: 150ms
    timingFunction: ease-out
components:
  button-primary-light:
    backgroundColor: '{colors.light.action}'
    textColor: '{colors.light.action-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-light-hover:
    backgroundColor: '{colors.light.hover}'
    textColor: '{colors.light.action-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-light-active:
    backgroundColor: '{colors.light.active}'
    textColor: '{colors.light.action-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-light-disabled:
    backgroundColor: '{colors.light.disabled}'
    textColor: '{colors.light.disabled-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-dark:
    backgroundColor: '{colors.dark.action}'
    textColor: '{colors.dark.action-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-dark-hover:
    backgroundColor: '{colors.dark.hover}'
    textColor: '{colors.dark.action-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-dark-active:
    backgroundColor: '{colors.dark.active}'
    textColor: '{colors.dark.action-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
  button-primary-dark-disabled:
    backgroundColor: '{colors.dark.disabled}'
    textColor: '{colors.dark.disabled-text}'
    rounded: '{rounded.pill}'
    typography: '{typography.label}'
---

## Overview

**Approved direction.** Organic Clarity pairs warm, natural forms with calm hierarchy and restrained playfulness. Oikela is an open-source personal digital ecosystem in development. The brand promise is effortless digital ownership. Write **Oikela** in prose, use the lowercase **oikela** artwork for the wordmark, and pronounce it OY-keh-lah. The tagline is **Your digital life. Effortlessly yours.**

**Authority.** The approved creative brief in Oikela's brand repository (`brand/reference/START-HERE.md`, v1.0) governs the identity, primitive palette, type families and visual direction. The Brand System v1.0.0 guide, token source and contrast report (`brand/README.md`, `brand/tokens.json`, `brand/qa/contrast.md`) document shipped production choices. Theme mappings, type metrics, layout, elevation, radius and motion below are those production choices, available for prototyping without implying separate creative approval. The application frontend supplies no visual rules for this handoff.

## Colors

**Approved foundation.** Deep Lagoon (`lagoon`, also mapped to Stitch `primary`) anchors identity and headings. Ocean Teal (`teal`) emphasizes interaction and brand details. Porcelain is the main light canvas, Linen is a warm alternate surface, Mist is a cool neutral, and Ink is the dark neutral and light-theme text foundation. Use Soft Eucalyptus for softer surfaces. Clay, Lavender, Honey and Sky add character in small doses.

**Production semantics.** Keep each foreground and background pair inside its mode.

| Roles | Usage |
|---|---|
| `page`, `alternate`, `surface` | Canvas, alternate regions and grouped surfaces |
| `text`, `muted`, `heading` | Primary copy, supporting copy and headings |
| `line` | Grouping and separation. Verify any boundary needed to perceive a control independently. |
| `action`, `hover`, `active` + `action-text` | Primary action and its interaction states |
| `link`, `focus` | Interactive text and keyboard focus |
| `disabled` / `disabled-text`, `selected` / `selected-text` | Unavailable and selected treatments |
| `info`, `success`, `warning`, `error` | Status foregrounds on page, alternate or surface. Add readable status text and use a recognizable icon where helpful. |
| `inverse` / `inverse-text` | Inverse treatment |
| `teal-text`, `lavender-text` | Accessible accent foregrounds |
| `icon-ink` + named capability surface | Capability icon and its tinted background. The capability tints carry no health or severity meaning. |

The production brand follows the system preference by default and allows explicit light/dark overrides. Use raw pastels for surfaces and decorative accents. The brand QA measures both themes for text, action states, focus, selected and disabled pairs, and capability icons. Recheck actual pairings when introducing a surface or override.

## Typography

**Approved families.** Use Outfit for display and headings, DM Sans for body and UI. The wordmark uses the supplied outlined asset. Use system monospace for technical content and keep operational details out of primary consumer copy.

**Production scale.** Outfit headings use weight 600. DM Sans uses 400 for reading and 500–600 for controls. The shipped wordmark uses Outfit 650 with optical spacing. The fluid heading sizes below retain the original CSS expressions in prose because Stitch's typed dimensions use single values.

| Role | Shipped size |
|---|---|
| Display | `clamp(2.625rem, 5.15vw, 5rem)` |
| Page title | `clamp(2rem, 3.2vw, 3.25rem)` |
| Section heading | `clamp(1.875rem, 2.8vw, 2.75rem)` |
| Subheading | `clamp(1.35rem, 1.8vw, 1.75rem)` |
| Body / support | `1rem` / `1.125rem` |
| Caption / label | `0.875rem` / `0.9375rem` |

Display leading is 1.03 with −0.035em tracking. Heading leading is 1.12 with −0.025em tracking. The body leading token is 1.55. Allow labels and supporting copy to wrap.

## Layout

**Production scale.** Use the spacing tokens for grouping and rhythm, a fluid outer gutter (`clamp(1.25rem, 5vw, 4.5rem)`) and the existing `76rem` container token. Use dividers to organize related content. Reflow content by priority at narrower widths and keep the main task visible. Choose screen composition during prototyping. Application grids, breakpoints, navigation dimensions and density variants remain open.

## Elevation & Depth

**Production choice.** Prefer surface changes and dividers for structure. Use elevation only where grouping or separation helps. The brand ships one shadow, `0 12px 40px rgb(24 46 48 / .12)`, and a `1px` border token. Additional elevation tiers and overlay treatments remain open.

## Shapes

**Approved mark.** The Living Gather — Soft Spiral has four unequal organic forms, a center dot and flowing negative space. Use the supplied artwork and preserve the orientation, asymmetry and silhouette. Keep the proportions and original colors of the chosen variant. Rounded shapes and layered natural forms can echo its curves. Warm landscape imagery fits expressive sections.

**Production rules.** Small, medium and large radii follow the production scale above, with a pill radius for primary actions. Use at least half the center dot's diameter as external logo clear space. The standalone full-color mark has a practical minimum of 24 px. Use the supplied white-on-Lagoon tile at 16 px. The production site tested the horizontal lockup starting at 118 CSS px wide. Use at least 240 px for a tagline lockup and check legibility in context. Keep logos clear of busy imagery.

## Motion & Micro-interaction

**Production choice.** The existing fast transition is 150 ms ease-out. Keep transitions gentle and honor reduced-motion preferences. Communicate progress, completion and failure in text independently of animation.

## Voice & Content Strategy

Speak warmly, plainly and directly. Lead with everyday outcomes and use short sentences in active voice. Explain what happened, what it means and what the person can do next. Describe uncertainty and protection honestly. Keep provider detail available to administrators at the point of need. Use capability names people recognize, such as Photos, regardless of the underlying provider.

## Components

**Established production guidance**

- **Primary action.** Use the pill radius and the matched action fill and text tokens for the selected theme. Keep the semantic hover, active, disabled and focus treatments distinct.
- **Secondary action.** Match the primary action's dimensions and use the link foreground with a visible border. Underline inline text links.
- **Forms.** Provide visible, explicit labels and readable status and error text. For keyboard focus, use the semantic focus token with a 3 px outline and 3 px separation.
- **Grouped surfaces and selection.** Use the semantic surface and divider roles for structure. Pair selected fill and text with a perceivable selection cue and programmatic state.
- **Iconography.** Capability and principle icons use a 24-unit viewBox and a 1.65-unit rounded stroke with consistent optical weight. Use simple pictograms, soft rounded backgrounds and thematic foregrounds. Treat icons beside equivalent visible labels as decorative. Give icon-only controls accessible names.
- **Logo.** Use [asset guidance](README.md#logos) to choose a light, dark or single-color export. SVG is preferred. Use transparent PNG where needed.

**Accessibility requirements.** Target WCAG 2.2 AA. Use semantic headings, meaningful labels and text alternatives, a skip link where appropriate, full keyboard navigation and visible, unobscured focus. Use the brand QA thresholds of 4.5:1 for text and 3:1 for meaningful icons and focus indicators. Test required control boundaries against adjacent surfaces. Check narrow and wide layouts, zoom/reflow, both themes, reduced motion, assistive technology and keyboard use. Use words or meaningful symbols alongside status colors.

**Open for prototype review.** App shell, wizard and progress patterns, dialogs, lists and tables, detailed input states, and destructive-action styling need review. Carry those as explicit prototype choices using the established brand roles.

## Do's and Don'ts

- Use the approved palette, quiet neutral surfaces and the original logo exports.
- Keep everyday tasks clear and place technical detail where the person needs it.
- Avoid stretching, mirroring, recoloring or adding effects to the logo. Avoid substitute flowers, pinwheels or generic infrastructure symbols.
- Avoid raw pastel text, color-only state and fabricated success or protection claims.
- Label new patterns and tokens as proposals for design review before adoption.
