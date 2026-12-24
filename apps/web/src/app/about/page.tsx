import type { Metadata } from "next";
import { LegalPageView } from "@/components/legal-page";
import { about, aboutUpdated } from "@/lib/about";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const { locale } = await getI18n();
  return { title: `${about[locale].title}: Acelera News`, description: about[locale].intro };
}

export default async function Page() {
  const { locale, messages } = await getI18n();
  return <LegalPageView page={about[locale]} locale={locale} messages={messages} updated={aboutUpdated} />;
}
