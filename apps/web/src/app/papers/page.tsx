import type { Metadata } from "next";
import { getI18n } from "@/lib/i18n/server";
import { DiscoveryPage } from "@/components/discovery-page";
import type { SearchValues } from "@/lib/discovery";

export async function generateMetadata(): Promise<Metadata> {
  const { messages: m } = await getI18n();
  // EXCEPTION to copy/pipe-separator: preserve the existing browser-title brand convention, not body copy.
  return { title: `${m.papers} | Acelera News`, description: m.feedDescription };
}

export default async function Papers({ searchParams }: { searchParams: Promise<SearchValues> }) {
  return <DiscoveryPage area="papers" search={await searchParams} />;
}
