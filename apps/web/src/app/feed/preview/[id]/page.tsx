import { notFound } from "next/navigation";
import { PreviewReader } from "@/components/preview-reader";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata() {
  const { messages: m } = await getI18n();
  return { title: `${m.preview} | Acelera News`, robots: { index: false, follow: false } };
}

export default async function PreviewReadingPage({ params }: { params: Promise<{ id: string }> }) {
  if (process.env.NODE_ENV !== "development") notFound();
  const { id } = await params;
  const { previewArticles } = await import("@/preview/articles");
  const article = previewArticles.find((item) => String(item.id) === id);
  if (!article) notFound();
  return <div className="site-shell"><SiteHeader active="feed" /><main id="main-content" className="reading-main"><PreviewReader article={article} /></main><SiteFooter surface="feed" /></div>;
}
