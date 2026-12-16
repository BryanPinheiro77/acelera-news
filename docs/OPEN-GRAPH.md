# Open Graph artwork

The sharing image is the 1200 × 630 newspaper composition approved by Bryan on
2026-12-16: Tektur signature, Archivo headline, Inter supporting copy and a
perspective newspaper stack on the right. The stack is vertically centered and
its picture contains the AceleraDev community logo on a dark background.
Acelera News retains its own electric-N symbol and mint/dark green identity.

## Delivery and provenance

`apps/web/src/app/opengraph-image.png` is the approved, pre-rendered composition.
`opengraph-image.alt.txt` supplies its accessible description. Next.js discovers
both through its static metadata file convention, includes dimensions in the
page metadata and serves the PNG without font loading or image generation at
request time. Changing the asset changes the generated metadata URL cache key.

The newspaper was composed in HTML/CSS and captured locally at 1200 × 630,
with Oswald and Libre Caslon Text for newspaper typography. Its headings and
column rules are decorative marketing artwork, not real publications.
The community logo came from the image used on the
[AceleraDev waiting-list page](https://aceleradev.com.br/lista-de-espera/):
`img/v3/5TG7G4YXHDZJ5Q5Y9R0WQ4A553.png`, retrieved on 2026-12-16.
Bryan explicitly requested its inclusion. The third-party mark retains its
owner’s rights; its inclusion does not establish official endorsement.

The former AI-generated publication illustration remains at
`public/brand/og-news-stack.png` as a historical brand asset; it is no longer
used by sharing metadata. It was created on 2026-12-09 through image generation
and contains abstract sheets, not real articles.

## Verification

Build/start the web application and inspect the landing’s `og:image` metadata,
then fetch its advertised `/opengraph-image.png` URL. The sharing E2E check
verifies the URL, alt text, HTTP response and actual PNG dimensions.
Set `SITE_URL` to the approved origin for deployment. Local checks do not
verify external social crawler behavior or invalidate already shared previews.
