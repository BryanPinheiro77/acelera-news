---
name: Acelera News
description: An independent editorial technology hub with a community-rooted identity.
colors:
  primary: "#65d8c6"
  primary-light: "#076b57"
  background-dark: "#0b100f"
  background-light: "#f4f7f4"
  surface-dark: "#111a17"
  surface-light: "#e7eeea"
  ink-dark: "#f1f5ef"
  ink-light: "#142d27"
  muted-dark: "#a2b2aa"
  muted-light: "#4f665e"
  line-dark: "#2a3932"
  line-light: "#c5d3cb"
typography:
  display:
    fontFamily: "Archivo, sans-serif"
    fontSize: "clamp(3.1rem, 5.6vw, 5.25rem)"
    fontWeight: 900
    lineHeight: 1.02
    letterSpacing: "-0.04em"
  brand:
    fontFamily: "Tektur, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    letterSpacing: "-0.025em"
  body:
    fontFamily: "Inter, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.75
rounded:
  control: "12 px"
  panel: "20px"
spacing:
  compact: "8px"
  group: "16px"
  section: "32px"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "#08271e"
    rounded: "{rounded.control}"
    padding: "16px 20px"
---

# Design System: Acelera News

## Overview

**Creative North Star: "A community's reading desk"**

The product connects Brazilian and international technology coverage to its
original sources. It borrows visual energy from AceleraDev through confident
typography and a green/turquoise family, while using an original identity.

This file records the working implementation. Bryan selected the electric-N direction
(concept 3); the current symbol is its first clean vector reconstruction.
The marketing landing and reading product have distinct composition and navigation.
A dark or light theme follows the device until a reader chooses otherwise.

**Key Characteristics:**

- Strong Archivo headings, quiet Inter reading text.
- Cool mint accents with light and dark neutral surfaces.
- Rounded controls and panels; compact desktop cards and mobile editorial lists.
- A proposed pixel lightning mark, selected from concept 3, with typography comparison at /brand.

## Colors

### Primary

Mint is the dark-theme emphasis and the fixed cover color. Deep teal serves
the same role on light backgrounds to preserve text contrast. Accent is reserved
for actions, selected preferences, and a small number of identity moments.

### Neutral

Near-black green and cool paper are the two page grounds. Surface tones separate
panels, while muted text carries secondary context.

**The One Emphasis Rule.** Selected theme state is visible, but persistent reading
metadata must remain quieter than article titles.

## Typography

Tektur 600 is the selected wordmark family. Archivo is the display family and
Inter is the body family. Use Tektur only for the brand signature, including the
footer, exported wordmarks, and the Open Graph signature.
Both are self-hosted through Fontsource. The inspected AceleraDev opening uses
Archivo 900 and Inter 400; this is observed typography, not an official brand guide.

Landing display follows the frontmatter. Section headings use 700 weight and
clamp(2rem, 3.3vw, 3rem). Feed headings are 2rem rather than a marketing display.
Body text uses comfortable line height and bounded measures.

Jersey 10 is an experimental wordmark face in the /brand study only. It approximates
the pixel character of Bryan's Discord reference; the source font is unidentified.
Do not use it for article text or silently treat it as an accepted wordmark.

## Layout

The shared container is 1280px wide with 56px desktop gutters, 32px below 1000px,
and 20px below 700px. Landing sections may use two columns. At 700px, content
stacks and header utilities move below the wordmark. The feed uses three-column cards from 1150px, two columns from 900px, and
flat editorial rows below 900px. The same responsive treatment is accepted for future topic pages. Cards
do not require images; summaries are visually limited to four lines on desktop,
while the original source remains directly accessible.

**The Separate Experience Rule.** / explains the project; /feed is the reading
product. The landing hero has no feed button. Selected CTAs lower on the landing
lead into the product. Product header and logo return to /feed; About is secondary.

## Elevation & Depth

The landing hero keeps the mint “TECH EM PAUTA” typography poster, with a
20px corner radius and subtle desktop rotation. Its type scales to the panel's
content width so the full word fits on mobile. The 3D artwork belongs only to the
Open Graph export; it is not the landing cover. Public interface copy omits
study-project and independent-initiative descriptions at Bryan's request.

Use flat surfaces and tonal separation rather than decorative glows or glass.
No backdrop blur is implemented. Text and controls remain visible without
entrance animation. Theme changes use the Financebot landing's circular reveal:
a circle expands from the selected button over 650ms, using the shared theme
motion tokens. Reduced-motion preference and unsupported browsers change themes
immediately. Selecting a preference with the same resolved color scheme does not
animate. Device-driven and cross-tab changes remain immediate. Other color/arrow
transitions use shared duration/easing tokens and respect reduced motion.

## Shapes

The Open Graph export uses a dark green/mint backdrop, left-aligned signature and
headline, and original rounded 3D publication artwork on the right. This fixed
sharing composition is separate from the flat reading UI. See docs/OPEN-GRAPH.md.

Controls use the control radius, panels the panel radius. GitHub access is a
44px circular link. Theme selection is a custom three-button segmented group,
not a native select menu. The proposed brand symbol uses crisp pixel steps.

The electric-N symbol is selected; /brand retains the selected Tektur/Jersey 10 comparison. Do not copy the AceleraDev logo,
Discord artwork, video, or testimonial claims.

## Components

- SiteHeader: surface-specific navigation, theme control, and landing GitHub link.
- ThemeControl: system/light/dark, accessible labels, pressed state, persistence,
  and a storage-unavailable fallback. Icons come from Radix Icons.
- Primary link: rounded accent surface with a library arrow.
- Feed: actual API records, initial loading skeletons, distinct empty/error states,
  append pagination and a fixed reader-applied update notice. Skeletons do not
  animate. Background failures retain the existing view; no synthetic news is
  bundled into product code.
- BrandStudy: isolated review surface, one type treatment at a time, excluded from indexing.
- Logo: original SVG path data in src/lib/brand-marks.json, reusable in exports.

**The Honest Availability Rule.** Upcoming translation, accounts, and notifications
must not appear as functioning controls.

## Do's and Don'ts

- Do preserve original-language articles and clearly labeled enrichment.
- Do test both color schemes and keyboard interaction.
- Do keep reading dense enough to reach content quickly.
- Do keep institutional material out of the product header.
- Don't hide content behind a splash or animate article text.
- Don't replace the product identity with a component library's demo styling.
- Don't silently replace the selected electric-N direction with a new symbol.

The fictional populated preview reuses the accepted News/Papers and multi-topic
discovery navigation. Its fixture assignments remain isolated from production data.
Empty selections have an explicit fictional-example message and reset action.

The reading navbar keeps one rounded enclosure with the wordmark, discovery
navigation and a person-icon Account and preferences disclosure at the far right.
The logo returns to /feed. Account actions remain disabled under Em breve until
authentication exists. See ADR 0020 for the menu and ADRs 0017/0018 for discovery.

The account menu groups signed-out account availability, platform language and the
existing custom System/Light/Dark control with visible labels. Its 44px person-icon
trigger has the accessible name Conta e preferências in Portuguese. The solid panel
stays within viewport gutters and scrolls inside the height available below its
anchor. Theme and language mechanisms are unchanged.
Escape closes it and restores trigger focus; pointer/focus outside closes it without
stealing content focus. Language submission retains pending/error feedback, autonyms,
server-set cookies and focus restoration. The scope help explains interface/default
reading language and the clearing of article overrides. Theme persistence, device
default and the accepted reveal/reduced-motion guards are reused.

Preview filter results retain the short opacity/3px transition with existing motion
tokens, canceled on interruption and skipped for reduced motion. The preview uses fictional assignments; real discovery uses the Go-owned catalog.
The fixed Open Graph artwork remains the selected original composition.

The development-only feed preview demonstrates publication language using authored
fictional variants. Each card uses an explicitly labeled Reading language
inline disclosure and nearby original/demo-translation attribution with platform default, original and language autonyms. The
options expand in document flow, close on choice/Escape and restore trigger focus.
Real feed translation projection remains unavailable. The internal reader now
implements Go-backed language choice; stored-translation lookup is implemented, while live execution remains disabled.

The accepted Fluid pilot replaces the preview's long topic strip with News and
Papers disclosures. Text-only, multi-select topics expand within the same solid
rounded header enclosure and overlay content without changing reading position.
Selected topics match with OR inside the chosen area and remain selected when
switching areas. Escape/close restores trigger focus; outside pointer or focus
leaving the disclosure closes it. Native buttons retain Tab/Enter/Space behavior.
The accepted disclosure is shared by the development preview and real discovery. See docs/FLUID-UI.md.

The local #11 integration reuses this approved disclosure on `/feed`, `/papers`
and `/topics/{id}`. Hover opens the panel without changing the URL/results;
selection navigates with canonical IDs. Real topic chips link to dedicated
destinations and preserve the current reading area. Layout, locale/theme controls
and source links retain the existing design; no real classifier is activated.

Desktop disclosures open on mouse hover without changing results. Selecting an
area/topic applies it. Touch uses tap, keyboard uses Enter/Space/Escape, and hover
content can be reached across the header padding without premature dismissal.

Favicons frame the canonical electric-N vector inside a 64×64 rounded dark tile,
with an eight-unit inset and a 48-unit symbol. The symbol must not touch the icon
bounds. Regenerate the matching 16/32/48px ICO from icon.svg using the repository
scripts; do not crop a screenshot or change the header/Open Graph mark.

Internal reading uses /articles/{id}: card titles open in the same tab, with a
separate original-source link. A centered 720px column, Archivo heading and
comfortable Inter body retain the existing identity rather than copying Medium's
brand. Language/source controls precede prose; source attribution and available
dates stay visible. The source-summary heading precedes prose; detailed scope/correction context
follows in a disclosure.
Unavailable, pending and failed translations have honest messages and an explicit
original alternative. No full-text or AI-chat control is implied by this layout.
/feed/preview/{id} reuses the reading layout with clearly labeled authored fixtures;
both preview routes are blocked in production.

## UX audit corrections

The light accent is #076b57 to retain readable small text on both paper and card
surfaces. Standalone text/footer links provide at least 44px of clickable height.
Feed and reader skeletons reserve multi-line headings and summary space; reader
skeletons also reserve attribution/tools. Their geometry approximates variable
content and is not a zero-CLS guarantee.

Development-preview notices keep fictional/demo status visible and put longer
mechanics behind a native disclosure. Card language provenance is also a native
disclosure, with library chevrons, preserved original-language details and working
keyboard choices. Reader failures use article-specific copy; missing routes use
the shared themed shell and translated recovery text.


## Landing presentation, news and motion (#58)

The landing tells one reading story: the project proposition, News/Papers as two
ways into shared topics, a three-step interface walkthrough, the current News
sample, reading controls and provenance, current/planned capabilities, practical
questions and a concrete open-reading CTA. The selected identity, electric N,
Tektur/Archivo/Inter, mint TECH EM PAUTA cover and theme controls remain.

The walkthrough is server-rendered and uses native radios plus scoped CSS. It
shows format/topic selection, admitted internal reading and source/language
context. A persistent caption identifies the interface demonstration; the text
is schematic and contains no news claim, actual source, date, metrics or sample
publication. It calls no API and stays separate from the real News section.
Keyboard selection and no-JavaScript reading work. The feed-update example also
labels itself as an example, rather than claiming new content exists.

The News section remains after the entire project presentation and before
#reading, with up to 3 publications, existing Go filtering/localization and one
bounded read. Rounded desktop ready/loading geometry, mobile editorial list,
four-line preview bounds, attribution, internal titles, separate original links
and pending/failure/retry/empty semantics remain unchanged.

The cover now has a finite editorial composition, superseding the rejected
12 px settle: a sheet mask opens, the masthead appears, then whole title lines
rise inside individual line masks. Existing 600/220/90 ms timing tokens and
ease-out produce a 960 ms maximum sequence. The stage owns masking; the inner
cover owns static tilt and hover. No animated rotation/scale, floating, blur or
letter-level article effects. Hero text and discrete scroll reveals keep their
existing behavior and 128 px observer inset.

Default server/no-JS/reduced-motion content is visible. Hidden tabs, preference
changes, focus, removal and unmount cancel all layers through the owning cover
stage and release pending content. Busy/visible skeleton pulse pauses with a
specificity-matched hidden rule; it stops offscreen, after pending or in reduced
motion. The existing regression checks actual frozen time and resume.

Reference principles were adapted from Octo, Pulso, LockIn and NUX: explain the
mechanism with a product frame, connect each feature to an action, show the
sequence of use, and keep capability limits and the next step concrete. No
external code, assets, commercial claims, pricing or visual identity is copied.
See [surface record](docs/LANDING-RECENT-NEWS.md) and
[author audit](docs/audits/killer-landing-2026-12-14.md) for evidence and limits.
