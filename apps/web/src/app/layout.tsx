import { ReadingPreferencesProvider } from "@/components/reading-preferences";
import { ReleaseWatcher } from "@/components/release-watcher";
import type { Metadata } from "next";
import { getI18n } from "@/lib/i18n/server";
import { accountOrigin } from "@/lib/account-origin";
import { AccountAccessProvider } from "@/components/account-menu";
import { I18nProvider } from "@/components/i18n-provider";
import "@fontsource/archivo/500.css";
import "@fontsource/archivo/600.css";
import "@fontsource/archivo/700.css";
import "@fontsource/archivo/800.css";
import "@fontsource/archivo/900.css";
import "@fontsource/inter/400.css";
import "@fontsource/inter/600.css";
import "@fontsource/tektur/600.css";
import "./globals.css";

export async function generateMetadata(): Promise<Metadata> {
  const { locale, messages: m } = await getI18n();
  return {
    metadataBase: new URL(process.env.SITE_URL ?? "http://127.0.0.1:3000"),
    title: "Acelera News",
    description: m.feedDescription,
    openGraph: { siteName: "Acelera News", locale: locale === "pt-BR" ? "pt_BR" : locale === "en" ? "en_US" : "es_ES", type: "website" },
  };
}

const themeScript = `try{const t=localStorage.getItem('acelera-news-theme');if(t==='light'||t==='dark')document.documentElement.setAttribute('data-theme',t)}catch{}`;

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const { locale, messages } = await getI18n();
  return (
    <html lang={locale} data-scroll-behavior="smooth" suppressHydrationWarning>
      <head><script id="theme-init" dangerouslySetInnerHTML={{ __html: themeScript }} /></head>
      <body>
        <I18nProvider locale={locale} messages={messages}>
          <a className="skip-link" href="#main-content">{messages.skip}</a>
          <AccountAccessProvider enabled={Boolean(accountOrigin())}>
            <ReadingPreferencesProvider>{children}</ReadingPreferencesProvider>
          </AccountAccessProvider>
          <ReleaseWatcher />
        </I18nProvider>
      </body>
    </html>
  );
}
