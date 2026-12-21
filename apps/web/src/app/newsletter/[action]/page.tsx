import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { NewsletterForm } from "@/components/newsletter-form";
import { getI18n } from "@/lib/i18n/server";

export const metadata: Metadata = { robots: { index: false, follow: false }, referrer: "no-referrer" };

export default async function Page({ params }: { params: Promise<{ action: string }> }) {
  const { action } = await params;
  if (action !== "confirm" && action !== "unsubscribe") notFound();
  const { messages: m } = await getI18n();
  return <div className="site-shell"><SiteHeader active="feed" /><main id="main-content" className="reading-main newsletter-page">
    <div><h1>{action === "confirm" ? m.newsletterConfirm : m.newsletterUnsubscribe}</h1>
      <p className="newsletter-intro">{action === "confirm" ? m.newsletterConfirmHelp : m.newsletterUnsubscribeHelp}</p></div>
    <NewsletterForm key={action} action={action} />
  </main><SiteFooter surface="feed" /></div>;
}
