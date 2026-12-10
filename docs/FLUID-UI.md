# Fluid UI Evaluation

- Date: 2026-12-09
- Status: Evaluated; adoption proposed, not installed.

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

The current theme control remains our existing component with Radix icons; no
Fluid CLI, agent skills, package, or animation has been installed. Bryan requested
evaluation, not a framework migration. Provider/API credentials are not involved.
