import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { legalUpdated } from "@/lib/legal";
import type { Locale } from "@/lib/i18n/locales";
import type { Messages } from "@/lib/i18n/messages";

type LegalPage = { title: string; intro: string; sections: { heading: string; body: string[] }[] };

export function LegalPageView({ page, locale, messages: m, updated = legalUpdated }: { page: LegalPage; locale: Locale; messages: Messages; updated?: string }) {
  return <div className="site-shell">
    <SiteHeader active="feed" />
    <main id="main-content" className="reading-main legal-page">
      <h1>{page.title}</h1>
      <p className="legal-intro">{page.intro}</p>
      {page.sections.map((section) => <section key={section.heading}>
        <h2>{section.heading}</h2>
        {section.body.map((paragraph) => <p key={paragraph}>{paragraph}</p>)}
      </section>)}
      <p className="legal-updated">{m.legalUpdated} <time dateTime={updated}>{new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(updated))}</time></p>
    </main>
    <SiteFooter surface="feed" />
  </div>;
}
