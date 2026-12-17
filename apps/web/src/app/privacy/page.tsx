import type { Metadata } from "next";
import { LegalPageView } from "@/components/legal-page";
import { getI18n } from "@/lib/i18n/server";
import { privacy } from "@/lib/legal";

export async function generateMetadata(): Promise<Metadata> {
  const { locale } = await getI18n();
  return { title: `${privacy[locale].title}: Acelera News`, description: privacy[locale].intro };
}

export default async function Page() {
  const { locale, messages } = await getI18n();
  return <LegalPageView page={privacy[locale]} locale={locale} messages={messages} />;
}
