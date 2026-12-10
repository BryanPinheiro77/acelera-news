import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { FeedPreviewContent } from "@/components/feed-preview-content";
import { SiteFooter } from "@/components/site-footer";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const { messages: m } = await getI18n();
  return { title: `${m.preview} | Acelera News`, robots: { index: false, follow: false } };
}

export const dynamic = "force-dynamic";

export default async function FeedPreview() {
  if (process.env.NODE_ENV !== "development") notFound();

  const { previewArticles } = await import("@/preview/articles");

  return (
    <div className="site-shell">
      <FeedPreviewContent items={previewArticles} />
      <SiteFooter surface="feed" />
    </div>
  );
}
