# Issue #74 independent review — TypeScript tooling

Repository BryanPinheiro77/acelera-news, branch refactor/typescript-tooling.
Request msg_f88101299755; reviewer session orca_session_id:6dea1831-720c-4dbd-a461-006150f131a7.
Base: 0266a7d159a3eaa067c2200a69176bd6b5cf9fdd.
Final reviewed commit: fff3688263f22d9c94216bac8cac9262723fd8ed.
Final complete binary diff SHA256: be1dd7e4edb9326114264b3fdd4b8f72e793de0a9655fef172e4208413fe2063.

The request initially supplied staged changes (SHA256 869cd0d7ba3b1fe482249572c3e61b845567e61fb4f965b1c68237cd6bd0ad22). The author then committed the batch and updated only HANDOFF verification status. That final documentation was read too. Head, diff fingerprint and clean tree rechecked at completion.

## Findings

No blocking functional issue found. One nonblocking documentation correction:

- P3 — README.md:72: the repository tree still lists root scripts/ as the canonical brand/favicon generator location. This commit removes both tracked files from that directory and moves generation to apps/web/scripts/. A contributor following the tree is sent to a location no longer present in the committed tree. Replace that row with apps/web/scripts/ (or describe it under apps/web/) to match the correct regeneration instructions later in the README.

## Complete scope and design assessment

Reviewed all twenty changed/renamed/deleted files, including the former Python generator and favicon implementation, the seven Node suites, four Orca suites/helper, package/configuration and documentation. Followed imports/callers and examined CI/Makefile, package lock, ESLint/Next/Playwright configs, relevant current parsers/helpers and installed Next16.5.1 documentation. No changed generated assets or unread binaries are part of this patch.

Moving the generators into the web package reuses installed sharp/font assets and makes native Node resolution straightforward. Explicit ESM and erasableSyntaxOnly fit direct .ts execution; no transpiler/dependency is needed. Keeping the standard .mjs ESLint configuration avoids a separate loader/dependency. The package lock/dependency set, CI workflow, Makefile, application Go/CSS and migrations remain unchanged.

The annotations preserve behavior rather than replacing runtime checks with casts. JSON-facing browser helper values remain unknown and are narrowed with assertions. Header assertions now use Headers and check case-insensitively. Negative parser fixtures retain their invalid shapes. The stale translationNotice assertion previously compared undefined with loading; replacing it with a nonempty readingUnavailable assertion tests the intended shipped message.

The typed discovery preflight also validates the current article response contract. Browser-side JavaScript embedded as strings remains runtime browser code, not statically checked DOM code; the migration does not certify those embedded programs through TypeScript alone. The helper's tab creation/closure, loopback restriction, CLI selection and existing synthetic-only fixtures remain intact.

Generated SVG layout, embedded font/license and ICO sizes/encoding remain equivalent. No external asset/font service or new rights are introduced.

## Independent verification

Executed only in exact-commit disposable export /tmp/acelera-74-review.kxQIFa. Installed packages were copied without installation. No author checkout, .next or assets were modified.

Passed independently:
- All 28 Node tests with Node26.13.0.
- All 28 tests with coverage under cached Node24.24.0, the CI major. No failures or skips.
- ESLint with zero warnings, Next typegen and strict TypeScript checks.
- Production Next build on Node24.24.0 with a minimal synthetic environment, telemetry disabled and API_ORIGIN pointed at a closed loopback port.
- Both TypeScript generators on Node24.24.0; SHA256 comparison of all six generated SVG/license/ICO files matched the committed bytes.
- Playwright test discovery on Node24: all nine cases across Chromium/Firefox/WebKit loaded successfully under the new ESM package.
- Cumulative git diff --check and unchanged dependency/CI/Makefile comparison.

Installed versions inspected: Next16.5.1, React19.3.1, TypeScript5.9.3. Installed Next documentation confirms native TypeScript/ESM next.config.ts support on the applicable Node versions.

Playwright --list is collection only, not nine executed browser cases. I did not independently run the Orca browser suites, the Go/PostgreSQL discovery fixture, the full Playwright matrix, Go suites or hosted CI for this local commit. The author's ten passing Orca checks remain author evidence, and the two unrerun browser/fixture groups are disclosed rather than claimed successful. The new ESM package was checked through build and Playwright discovery, but this does not substitute for exact-head hosted CI before merge.

No performance benchmark or runtime-resource improvement is claimed. Asset byte parity is measured output equivalence, not a rendering/performance certification. No specialists or replacement agents, dependency installations, database access, real source/provider calls, GitHub writes, push, merge or deployment occurred.

Assessment: no blockers in the complete reviewed tooling increment; correct the stale README tree row. Publication and merge remain under Bryan's separate authorization and exact-head CI process.
