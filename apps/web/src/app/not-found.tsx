import Link from "next/link";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata() {
  const { messages: m } = await getI18n();
  return { title: `${m.pageNotFound}: Acelera News`, robots: { index: false, follow: false } };
}

export default async function NotFound() {
  const { messages: m } = await getI18n();
  return <div className="site-shell">
    <SiteHeader active="feed" />
    <main id="main-content" className="reading-main">
      <h1>{m.pageNotFound}</h1>
      <p>{m.pageNotFoundDetail}</p>
      <Link className="button-primary" href="/feed">{m.backToFeed}</Link>
    </main>
    <SiteFooter surface="feed" />
  </div>;
}
