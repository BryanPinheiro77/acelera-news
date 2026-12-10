import type { Metadata } from "next";
import Link from "next/link";
import "@fontsource/jersey-10/400.css";
import { BrandStudy } from "@/components/brand-study";
import { ThemeControl } from "@/components/theme-control";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const { messages: m } = await getI18n();
  return { title: `${m.brandTitle} | Acelera News`, robots: { index: false, follow: false } };
}

export default async function BrandPage() {
  const { messages: m } = await getI18n();
  return (
    <div className="site-shell">
      <header className="site-header">
        <Link className="text-link" href="/">{m.backLanding}</Link>
        <ThemeControl />
      </header>
      <main id="main-content" className="study-main">
        <h1>{m.brandHeading}</h1>
        <p>{m.brandIntro}</p>
        <BrandStudy />
      </main>
    </div>
  );
}
