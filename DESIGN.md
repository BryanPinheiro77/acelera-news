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

The newspaper walkthrough uses self-hosted Oswald 700 for its masthead and Libre
Caslon Text for print headlines/body. Bryan approved this scoped editorial
presentation on 2026-12-16; it does not replace Archivo/Inter in the reading UI
or Tektur in the brand signature.

On phones (700px and below) the open spread is too narrow to read, so Bryan
chose on 2026-12-22 the same scroll-driven turning, one page at a time: the
paper is pinned below the section heading and each page turns over its left
edge onto the next with the desktop spring, darkening as it stands edge-on.
Pages take the tallest page's height, so stories print their quote and briefs;
phones shorter than 640px drop the briefs, and a page that still does not fit,
reduced motion or no script keep the stacked pages. In the two-page book, a
print shrinks to the room on its page instead of being cropped; with the tall
phone-layout prints (below 1280px wide or 800px tall) the print page drops its
column so the print stays legible.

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
headline, and a centered perspective newspaper stack on the right. Bryan
approved the AceleraDev community logo inside the newspaper picture on
2026-12-16. This fixed sharing composition is separate from the reading UI.
See docs/OPEN-GRAPH.md.

Controls use the control radius, panels the panel radius. GitHub access is a
44px circular link. Theme selection is a custom three-button segmented group,
not a native select menu. The proposed brand symbol uses crisp pixel steps.

The electric-N symbol is selected; /brand retains the selected Tektur/Jersey 10
comparison. The AceleraDev logo is limited to the explicitly approved newspaper
sharing artwork; it does not replace this project's identity or imply official
endorsement. Do not copy Discord artwork, video or testimonial claims.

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

The project proposition, combined formats/shared-topics group and walkthrough are
three visual chapters. The formats and topics share one quiet paper surface;
a major-section rule and spacing introduce the mechanism chapter, without rules
above each format heading. The explicitly illustrative demo uses a fixed mint
canvas, actual News uses neutral paper cards, and reading explanation uses a
green wash. Rounded matching ready/loading geometry and the mobile editorial
list remain. No random per-card colors or topic-color claims.

The native radio walkthrough remains server-rendered, labeled as demonstration,
and separate from actual News. On wide screens where its measured height fits
with 96px clearance, a small client enhancement centers the sticky frame and
advances when a label center crosses its center. First/last runway keeps the
anchors aligned through the sticky range. The state cue01/03 through03/03,
distinct selection/reading/context compositions and 300ms panel transition make
the change visible. Panels share a CSS grid area, reserving the largest intrinsic
height so switching does not move the frame or the article section.

Automatic following never writes page scroll or focus. A visibility observer
gates one scheduled animation-frame read of three labels per scroll event; no
React scroll state or perpetual loop. Manual choices survive small scrolls
(max 160px or 35% of viewport before resuming), and keyboard-focused controls
retain their choice. Narrow/short screens and no-JS use native manual selection;
scrolling from controls to the frame cannot replace the chosen step. Hidden tabs,
reduction, theme transitions, resize and unmount have explicit cancellation.

The cover's mask belongs to .cover-paper inside the tilted/hovering outer cover.
It uses only local positive insets, avoiding the prior negative stage mask across
a rotated, rounded, container-query surface. Sheet 600ms, masthead 90ms/220ms,
whole title lines180/270/360ms for 600ms, footer 450ms/220ms:960ms finite total.
Static/no-JS/reduced content remains visible. No animated rotation/scale, blur,
per-letter article effect or floating loop.

| Role | Motion |
|---|---|
| Hero | Existing six readable text groups with stagger. |
| Cover | Local paper reveal, masthead and whole-line composition; independent outer hover. |
| Section headings | 18px lift and opacity over 600ms, preserving the complete text group. |
| Supporting text/topics/FAQ | Anchored opacity transition over 600ms. |
| Format entries/News/loading rows | 20px lift over 600ms; up to 180ms sibling stagger only when they arrive together. Mobile rows still await their own arrival. |
| Walkthrough state | Clear numbered state cue plus 24px/300ms panel arrival, no frame-height animation. |

Re-entry requires a genuine full exit beyond an 80px outer margin. It does not
hide previously read blocks offscreen. Entrances use a symmetric 128px viewport
inset at normal heights (512px and above), so upward motion also begins after
enough content is visible. Smaller heights reduce the inset to preserve 256px of
usable viewport; at 256px or below it is zero. When resizing changes this inset,
the observer is rebuilt and already-visible content is released without replay
or re-hiding. There is no new scroll loop. Tiny
reversals and theme changes do not re-arm; focused content is never concealed.
Hidden/reduced/removal/unmount release pending content and cancel owned effects.
The cover composes again only after a full exit and return, never while it stays
visible. Default feed rows do not opt into landing motion.

Theme switching retains the 650ms circle from the selected button. Its group and
image-pair have no geometry animation; snapshots use object-fit:none, preventing
resampling. Resize, hidden tabs, reduction and unmount skip/cancel snapshots while
preserving the selected preference. Same-resolved-theme, device and storage
changes retain their existing immediate behavior. Stable-viewport Chromium/
WebKit baselines had an unnecessary UA geometry animation but identity transforms;
the exact reported Safari zoom was not reproduced on this host.

The News data contract is unchanged: up to3 published News after the entire
project and before #reading, one bounded localized read, no polling/pagination,
truthful attribution/translations/original links and pending/error/retry/empty
states. Demo data never fills the actual News section. See
[surface record](docs/LANDING-RECENT-NEWS.md) and
[author audit](docs/audits/killer-landing-2026-12-14.md).
