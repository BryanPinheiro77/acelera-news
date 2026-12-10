# Open Graph artwork

The 1200 × 630 sharing image uses a left-aligned Tektur signature, Archivo headline,
Inter supporting copy, and a three-dimensional publication stack on the right.
The dark green/mint palette belongs to Acelera News. Bryan requested the composition
and tactile depth seen in his Fleury, KPMG agent, aiiaHub, Ravel, Midea Web, and
aiia-drive project references. Their logos, copy, screenshots, and source assets
are not distributed with this repository.

`apps/web/src/app/opengraph-image.tsx` composes the actual fonts and electric-N
vector with `public/brand/og-news-stack.png`. Typography is rendered in code, so
the illustration cannot alter the selected lettering. The image is generated
during the Next.js production build, with no runtime AI calls.

## Illustration provenance

The transparent PNG is an AI-generated marketing illustration created on
2026-12-09 through the image-generation tool. It depicts abstract publications,
not actual articles or a screenshot of implemented product features. Two local
reference images informed material and lighting only; they remain outside Git.
The tool did not expose a specific model identifier.

Generation brief:

> Create an original isolated stack of rounded off-white publication sheets in
> three-quarter perspective, with mint abstract thumbnails and raised typesetting
> bars. Use refined matte paper/ceramic materials, upper-left lighting, soft contact
> shadows, transparent surroundings, and deep green ambient shading. No readable
> text, brands, numbers, people, browser chrome, or copied reference objects.

To inspect the final composition, build/start the web application and open
`/opengraph-image`. Set `SITE_URL` to the approved real origin before deployment;
local previews do not verify third-party social crawler behavior or caches.

## Verification

ESLint, TypeScript, and the production build passed. The local image endpoint
returned the inspected 1200 × 630 PNG with embedded fonts, illustration, and
unclipped copy. The landing metadata advertises the image, dimensions, and alt
text. The existing design scan passed its four static gates. Social-platform
crawling and cache invalidation remain unverified until deployment is approved.
