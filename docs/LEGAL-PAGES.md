# Public legal pages

The shared footer links to `/privacy` and `/terms`. Both routes are open without
an account, use the platform language cookie (Portuguese, English or Spanish)
and share the reading header, theme and footer. `src/lib/legal.ts` in `apps/web`
owns the displayed revision date and text; changing data handling requires
reviewing that text too.

Privacy copy describes the interface-language cookie, local theme preference,
tab-session release restoration (URL, scroll position and timestamp),
process-memory client limits and links to external publishers. Client entries
remain until capacity cleanup or process restart; the text does not promise a
timer-based deletion. It does not
introduce analytics, consent storage, accounts or tracking. Terms distinguish
source content from the MIT-licensed code and preserve third-party mark rights.
These routes implement presentation only; they do not change Go publication,
source admission, verification or translation policy.

The legal E2E checks follow footer links in all three locales and check readable
mobile/desktop layouts, revision metadata and links back to News and Papers.
