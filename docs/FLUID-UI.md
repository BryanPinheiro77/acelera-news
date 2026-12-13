# Fluid UI Evaluation

- Date: 2026-12-09
- Status: Navbar pilot accepted on 2026-12-12; development preview only.

## Verified sources

- [Project and license](https://github.com/useFluid/fluidui)
- [Component documentation](https://fluidui.willradoux.com/components/segmented-picker)
- [SegmentedPicker source](https://github.com/useFluid/fluidui/blob/main/registry/segmented-picker/SegmentedPicker.tsx)
- [Published motion package](https://www.npmjs.com/package/@usefluid/motion)

The npm registry reports @usefluid/motion 0.1.2, MIT, React >=18 as a peer, and
approximately 33 KB unpacked. Unpacked package size is not route bundle size.

## Fit

Fluid is a motion engine plus component source copied into a project, not a
replacement for Next.js or the product's visual identity. The engine has no
declared runtime dependencies in the inspected package metadata. React bindings
are client-side, so server-rendered pages should wrap only interactive controls.

The inspected SegmentedPicker provides a radio group, arrow-key navigation,
ResizeObserver measurement, and spring-driven selection. Its documentation claims
keyboard support, reduced-motion behavior, and touch sizing; these still need
verification in our integration before being treated as guarantees.

## Recommendation

Evaluate Fluid as a motion layer across the whole product, not just the landing:

| Product area | Candidate | Constraint |
| --- | --- | --- |
| Theme and view selection | SegmentedPicker | Keep persisted preference and keyboard semantics |
| Feed filters | PillTabs / SegmentedPicker | Real query state, no artificial loading delay |
| Account preferences | SpringSwitch | Future feature; preserve checked state and labels |
| Product dialogs | MorphDialog | Verify focus trap, Escape, and focus restoration |
| Delivery feedback | IslandToast | Real operation results and accessible announcement |
| Pending requests | MorphLoader | Only when there is actual work; reduced motion |
| Landing brand detail | Logo Wipe | Optional; never block reading with an entry splash |

These are candidates for future implementation, not enabled account/notification
features. Shared product tokens, not the library demo, define the appearance.

Evaluate one small component first: theme selection or future topic filters.
Map --fluid-* variables to existing tokens. Keep motion short, interruptible, and
respect reduced motion. Preserve static fallbacks and reading access.

Avoid an initial splash screen or animated article text: reading is the primary
task and should not wait for decorative motion. Keep logo animation optional.
Version 0.1.2 is early; pin the evaluated version and test React 19, SSR/hydration,
keyboard, reduced motion, layout, and route bundle cost before accepting adoption.

## Accepted navbar pilot

The following describes the merged pilot's original scope. The local #11
integration now reuses that disclosure as DiscoveryNav in both real discovery
routes and the fictional preview. Its dependency/version and motion behavior
are unchanged. This is limited reuse for the agreed discovery flow, not adoption
across unrelated controls. Production route bundle cost has not been measured
again; the historical preview chunk measurement does not apply to the new routes.

Bryan approved a pilot before wider adoption. `@usefluid/motion` is pinned to
0.1.2. Only `PreviewDiscoveryNav` imports the engine: a critically damped `firm`
spring moves the text-topic disclosure by four pixels. It does not animate layout
dimensions or fade the solid surface over readable content. Reduced motion jumps
to the target, including preference changes during animation; cleanup stops the
ticker on interruption/unmount. Existing CSS duration/easing tokens still own
hover and chevron transitions. This is an authored disclosure using the engine,
not a copy of Fluid's hamburger-oriented MenuMorph component.

The development-only `/feed/preview` groups text topics under News and Papers in
one rounded enclosure. Topics combine with OR inside the selected area; changing
area retains the topics. No selection means all topics in that area. A clear
empty state explains combinations with no fictional matches. Explicit English
topic IDs map to localized labels and the legacy fictional assignments. These
selectors are demonstration code, not production classification or authorization.
Production API filtering and topic routes remain issue #11 work.

The header keeps its wordmark, custom theme/language controls and far-right
disabled account affordances. The landing and real feed do not import the engine.
There is no Fluid CLI, copied registry component, provider or paid activation.
Wider adoption remains undecided. See [pilot audit](audits/fluid-navbar-pilot.md)
for measured checks and remaining limits.

Bryan's follow-up changes desktop opening to mouse hover. Hover previews an area
without filtering the feed; choosing an area or a topic commits that selection.
The panel heading identifies the previewed area. Pointer travel through header
padding remains inside the shared enclosure. Leaving it dismisses the panel,
except while keyboard-visible focus is inside the disclosure. Escape dismisses
hover-opened content even when focus is elsewhere, without moving that focus.
Touch retains tap opening; Enter/Space and the close button remain available.
