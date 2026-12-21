import type { Metadata } from "next";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { NewsletterForm } from "@/components/newsletter-form";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const { messages: m } = await getI18n();
  return { title: `${m.newsletter}: Acelera News`, description: m.newsletterIntro };
}

export default async function Page() {
  const { messages: m } = await getI18n();
  return <div className="site-shell"><SiteHeader active="feed" /><main id="main-content" className="reading-main newsletter-page">
    <div><h1>{m.newsletterTitle}</h1><p className="newsletter-intro">{m.newsletterIntro}</p><p>{m.newsletterSchedule}</p></div>
    <NewsletterForm />
  </main><SiteFooter surface="feed" /></div>;
}
