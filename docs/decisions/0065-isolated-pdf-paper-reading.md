# 0065 — Isolated PDF reading for paper explanations

- Status: Accepted and implemented.
- Date: 2026-12-24
- Amends: [ADR 0064](0064-paper-and-advisory-explanations.md), which
  explained SBC papers and arXiv papers without HTML from their record alone.
- Issue: #176

## Context and constraints

SBC proceedings offer PDFs only, and some arXiv papers have no HTML version
(1 in a sample of 10 production papers on 2026-12-24). Their explanations
rested on the abstract. PDFs come from outside and are untrusted. Their
parsers are a classic attack surface: memory-corruption exploits in C
readers, and files built to hang the reader or exhaust its memory.

What we measured locally on 2026-12-24 with 16 SBC PDFs (SBES, SBSeg, SBBD
and ENIAC), against Poppler's `pdftotext`:
- `github.com/ledongthuc/pdf` (pure Go) recovered about 8% of the words,
  joined without spaces. With spacing inferred from glyph positions it
  reached 92–96% on 12 files, but about 2% on all four SBBD papers, whose
  text it could not reach.
- `github.com/klippa-app/go-pdfium` in WebAssembly mode (PDFium, Chrome's PDF
  engine, compiled to WebAssembly and run by the pure-Go `wazero` runtime)
  recovered 97–99% on 15 files and 81% on the other. It took about 1.2 s and
  about 320 MB of memory per file, mostly to compile the module, against
  ~30 ms and ~12 MB for the pure-Go library.

Those measurements were taken on a Mac, not the VPS (4 GB of RAM, about
3.1 GB free, 1 vCPU).

What the sites say:
- arXiv's robots.txt allows `/pdf` with the same 15-second crawl delay as
  `/html`.
- SOL's (SBC's) robots.txt allows generic agents on article pages and
  downloads. It names about 35 crawlers for exclusion, among them AI crawlers
  (GPTBot, ClaudeBot, anthropic-ai) and research PDF downloaders, with the
  comment "IA, SEO comercial e coletores em massa não trazem leitores".
- SOL serves a PDF only within a session started on the article page: the
  download needs that page's cookie and the galley page as `Referer`.
  Otherwise it redirects back to the article.
- Papers SBC publishes through Springer (all 228 BRACIS papers in production)
  redirect to a DOI and are not open on SOL.

## Options

Library (decided first):
1. `ledongthuc/pdf`: smallest and fastest, but unusable on this corpus.
2. `go-pdfium` in WebAssembly: near-reference quality and a second isolation
   layer, at the cost of memory, ~13 MB of image size and five new modules
   (go-pdfium, wazero, go-commons-pool, uuid, x/sys).
3. Poppler `pdftotext` in the image: reference quality, but a C parser and a
   Debian-based image to patch (rejected in #176).

SBC access (decided after the robots.txt finding):
1. Read PDFs from arXiv only, and leave SBC papers on their record.
2. Option 1, and ask SBC for permission.
3. Read SBC PDFs too, sending the session cookie and `Referer` a browser
   sends, with the project's own User-Agent.

## Decision

Bryan chose `go-pdfium` on 2026-12-24 after the measurements, and SBC access
option 3 the same day, after seeing the robots.txt comment and the session
requirement. The author recommended option 1, because reading SOL's PDFs for
AI goes against the site's stated wish and the session step works around a
measure that keeps downloads on the site. Bryan accepted that risk. Our
crawler is not named in the robots.txt, and the request identifies the
project honestly. It does not claim to be a browser.

- **Which papers.**
  - arXiv: the HTML page first, then `https://arxiv.org/pdf/<id>v<version>`
    when the HTML cannot be read.
  - SBC: the article page's `citation_pdf_url`. It must be this article's
    download on SOL (same journal, same article id, HTTPS), or nothing is
    downloaded.
  - A redirect (Springer), a non-PDF response or any error leaves the record
    alone.
- **Download.**
  - Same rules as the story fetcher: HTTPS, public addresses only, no
    redirects. The response must be `application/pdf` and start with
    `%PDF-`. At most 10 MiB (`pdftext.MaxPDFBytes`) and 15 seconds.
  - SOL downloads send back the article page's cookies (at most eight, same
    host only) and the galley page as `Referer`.
  - Gates: one request every 15 seconds to arXiv (ADR 0064) and one every
    10 seconds to SOL, which states no crawl delay. The SOL gate covers the
    direct material readers only. The SBC OAI collector keeps its own
    accepted 2-second interval, so collection and PDF reads can overlap.
- **Isolation.** Each PDF is read by `cmd/pdftext`, a separate binary in the
  image, run once per file by the worker:
  - **Environment.** The child gets an empty environment, so the database URL
    and provider key never reach it. It runs in `/` with the file on stdin.
  - **Time.** The worker kills it after 30 seconds. The kernel limits it to
    30 seconds of CPU.
  - **Output.** The worker reads at most 48,000 bytes back, which must be
    UTF-8. Anything else is a failure.
  - **Inside the child.** PDFium runs in WebAssembly with no filesystem
    mounted (the library mounts `/` by default), linear memory capped at
    256 MiB, and execution stopped when its context ends. The Go memory limit
    is a soft 512 MiB. At most 60 pages are read.
  - **Failure.** A crash, hang, garbage output, or WebAssembly memory above
    its cap fails the child and falls back to the record-only explanation.
    The Go limit is soft and does not bound the child's whole RSS.
  - **What it does not isolate.** The child shares the worker's container,
    user and network. The empty environment keeps secrets out of it, but a
    flaw in the wazero runtime itself would run with those same rights.
- **Containers.** API, worker and migration containers run with a read-only
  filesystem, every Linux capability dropped and `no-new-privileges`. The
  worker is capped at 1 GB of memory and 256 processes/threads. That cap is
  shared by the worker and its child: under memory pressure the kernel may
  kill either, and the worker then restarts (`restart: unless-stopped`). A
  separate hard limit for the child would be needed to guarantee only the
  child dies. Verified
  locally: `pdftext` reads real PDFs in the distroless image under these
  settings without network, and with 150 MB of memory it dies without output.
- **Text.**
  - Control and private-use characters are dropped and whitespace is
    collapsed. Lines are joined within paragraphs.
  - The text is cut at its last references heading past the first third.
  - At most 12,000 characters are kept, which covers the opening sections.
  - LaTeX's detached cedilla is joined (`c¸` → `ç`). Other detached accents
    remain.
- **Trust.** The text is untrusted data, like any material (ADR 0058). It
  reaches the writer with role `paper`, is never stored and is credited to
  the paper's page.
- **No antivirus.** ClamAV would only match known signatures in files we
  never open or execute. The risk here is the parser, which the isolation
  bounds. An antivirus would add a daemon and signature updates, and protect
  against nothing this path does.

## Consequences

- SBC papers on SOL and arXiv papers without HTML are explained from their
  text, not only the abstract. BRACIS papers stay record-only.
- **Cost.** SBC explanations grow from record-only to up to about 24,000
  bytes of input, like arXiv papers with HTML (about USD 0.004 per call,
  estimated; ADR 0064). These are estimates, not invoices.
- **Resources.** Each PDF costs one child process for about 1.5–2.5 seconds
  and 340–430 MB RSS in the two real PDFs measured in the image (Colima, one
  core), not a ceiling. Only one runs at a time, because rounds are
  serialized.
- **Load on the sites.** An SBC paper costs two requests to SOL, spaced
  10 seconds apart. An arXiv paper without HTML costs one more arXiv request
  15 seconds later.
- **Rights and relations.** SBC could object or name our User-Agent in
  robots.txt. If it does, or asks, SBC PDF reading stops, by removing the SBC
  case from the reader or opting SBC sources out (`NoArticleBody`). The
  rights assessment of ADR 0064 applies unchanged. This is not legal advice.
- **Dependencies.** Five new modules are pinned in `go.sum`, watched by
  Dependabot and checked by `govulncheck` in CI. Licenses: go-pdfium MIT,
  wazero and go-commons-pool Apache-2.0, uuid BSD-3-Clause. The embedded
  PDFium module is BSD-3-Clause with its bundled libraries' own licenses.
- **Limits.** Scanned PDFs without a text layer yield no text and fall back to
  the record. Two-column order and detached accents are imperfect. The
  measurements cover 16 papers and a Mac, not the VPS. PDFium's C code and
  the embedded WebAssembly build were not audited.

## Revisit when

- SBC objects, changes its robots.txt, or offers an approved route.
- The child's time or memory on the VPS is much higher than measured.
- A pure-Go extractor reaches PDFium's quality on this corpus.
