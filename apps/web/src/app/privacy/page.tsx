import type { Metadata } from "next";
import { LegalPageView } from "@/components/legal-page";
import { getI18n } from "@/lib/i18n/server";
import { accountOrigin } from "@/lib/account-origin";
import { accountPrivacyState, privacy, privacyPolicy } from "@/lib/legal";

export async function generateMetadata(): Promise<Metadata> {
  const { locale } = await getI18n();
  return { title: `${privacy[locale].title}: Acelera News`, description: privacy[locale].intro };
}

export default async function Page() {
  const { locale, messages } = await getI18n();
  return <LegalPageView page={privacyPolicy(locale, accountPrivacyState(accountOrigin(), process.env.ACCOUNT_DATA_RETAINED))} locale={locale} messages={messages} />;
}
