import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getI18n } from "@/lib/i18n/server";
import { DiscoveryPage } from "@/components/discovery-page";
import { isTopic, topicCatalog, type SearchValues } from "@/lib/discovery";

type Props = { params: Promise<{ topic: string }>; searchParams: Promise<SearchValues> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { topic: id } = await params;
  const topic = topicCatalog.find((topic) => topic.id === id);
  if (!topic) notFound();
  const { messages: m } = await getI18n();
  // EXCEPTION to copy/pipe-separator: preserve the existing browser-title brand convention, not body copy.
  return { title: `${m[topic.message]} | Acelera News`, description: m.feedDescription };
}

export default async function Topic({ params, searchParams }: Props) {
  const { topic } = await params;
  if (!isTopic(topic)) notFound();
  return <DiscoveryPage area="news" topic={topic} search={await searchParams} />;
}
