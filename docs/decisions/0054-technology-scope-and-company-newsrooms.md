# 0054 — Technology scope check and company newsrooms

- Status: Accepted and implemented.
- Date: 2026-12-22
- Tracking: verification in production ([ADR 0043](0043-production-verification.md))

## Context and constraints

On 2026-12-22 production verification ran with DeepSeek for the first time.
The first six stories it checked were all withheld with
`retrieval_failure`.

The pipeline worked: searches and page downloads succeeded, and the cost was
under US$ 0.03. None of the stories, however, linked an official page in the
trusted registry. One Uber story, for example, linked only TechCrunch, and
Uber's newsroom was not listed.

Bryan asked for two things:
- more company newsrooms in the registry;
- a guarantee that only technology stories are published. NeoFeed and
  Baguete also publish general business news, which a bank's newsroom could
  confirm.

## Options

| Option | Tradeoff |
| --- | --- |
| Add company newsrooms (registry v5) and a technology flag in extraction | Keeps the official-source rule; the flag costs nothing extra because extraction already runs. |
| Accept two independent outlets for any story | Publishes more but loosens the rule; postponed. |
| Filter by topics from the existing classification | Topics cover only AI, security, development, science, open source and web, so gadgets, telecom or payments would be dropped. |

## Decision

1. **Technology flag.** `extraction-v5` adds `classification.technology` to the
   extraction contract, prompt and schema.
   - **True** when the story is mainly about technology: software, hardware,
     devices, AI, the internet and digital services, telecommunications,
     cybersecurity, computing research, or a technology company's products,
     launches, incidents or technical decisions.
   - **False** when technology is incidental: earnings, stock moves,
     executives, lawsuits, politics, sports or general economy news.

   The extraction prompt version is `extract-baseline-v7`. A false flag
   records a withheld result with the new reason `out_of_scope`
   (migration 026) right after extraction. Retrieval and assessment are
   skipped, and the withheld result is terminal for that content version, so
   the story is never paid for again.
2. **Registry v5.** It adds company newsrooms that technology stories often
   cite. Each was checked from the production host to serve its articles
   without redirects:
   - Uber's newsroom, Waymo, CrowdStrike, Palo Alto Networks and Zoom;
   - the Nubank blog, Anatel news, the TOTVS blog and Positivo Tecnologia's
     site, whose articles sit at the site root;
   - the investor relations sites of Banco Inter, Bradesco, Banco do Brasil,
     TIM and Magazine Luiza.

   Some sites are not listed:
   - Itaú, Santander, Caixa, iFood and Telefônica refuse automated requests;
   - Banco Central news pages need JavaScript.

   Worker logs report the outcome `out_of_scope`, and the pipeline report
   counts `verification.out_of_scope`, so the share of non-technology stories
   can be measured.

## Consequences

- Non-technology stories leave the queue after one extraction call.
- More stories about the listed companies can find official confirmation.
  Stories about companies without a reachable newsroom still depend on search
  results within the registry.
- **Limits.**
  - The flag is a model judgment, so a borderline story can be withheld or
    let through.
  - The verification rate after this change has not been measured yet.
  - Investor relations sites often publish PDFs, which retrieval does not
    read.

## Revisit when

- A day of production checks shows the pass rate and the out-of-scope share.
- Readers report missing technology stories.
- A blocked newsroom becomes reachable.
