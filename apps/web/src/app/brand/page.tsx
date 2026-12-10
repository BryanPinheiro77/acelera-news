import type { Metadata } from "next";
import Link from "next/link";
import "@fontsource/jersey-10/400.css";
import { BrandStudy } from "@/components/brand-study";
import { ThemeControl } from "@/components/theme-control";

export const metadata: Metadata = {
  title: "Estudo de marca | Acelera News",
  robots: { index: false, follow: false },
};

export default function BrandPage() {
  return (
    <div className="site-shell">
      <header className="site-header">
        <Link className="text-link" href="/">Voltar à landing</Link>
        <ThemeControl />
      </header>
      <main id="main-content" className="study-main">
        <h1>Um raio. Uma direção.</h1>
        <p>Um estudo para aproximar o News da energia da comunidade, com desenho próprio.</p>
        <BrandStudy />
      </main>
    </div>
  );
}
