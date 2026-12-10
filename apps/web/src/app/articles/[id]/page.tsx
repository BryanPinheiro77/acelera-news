import { notFound } from "next/navigation";
import { ArticleReader } from "@/components/article-reader";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata() {
  const { messages: m } = await getI18n();
  return { title: `${m.articleReading} | Acelera News`, robots: { index: false, follow: false } };
}

export default async function ReadingPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[1-9]\d{0,15}$/.test(id) || !Number.isSafeInteger(Number(id))) notFound();
  return <div className="site-shell"><SiteHeader active="feed" /><main id="main-content" className="reading-main"><ArticleReader id={Number(id)} /></main><SiteFooter surface="feed" /></div>;
}
