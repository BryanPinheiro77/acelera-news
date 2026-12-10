import type { Metadata } from "next";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

export const metadata: Metadata = {
  title: "Feed | Acelera News",
  description: "O espaço de leitura do Acelera News. Notícias e pesquisas do Brasil e do mundo, conectadas à fonte.",
};

export default function Feed() {
  return (
    <div className="site-shell">
      <SiteHeader active="feed" />
      <main id="main-content" className="feed-main">
        <div className="feed-heading">
          <h1>Publicações</h1>
          <p>Tecnologia do Brasil e do mundo, com acesso à fonte original.</p>
        </div>
        <section className="feed-content" aria-label="Feed de notícias">
          <div className="feed-empty">
            <div className="empty-mark" aria-hidden="true"><span /><span /><span /></div>
            <h2>Estamos preparando<br />as primeiras leituras.</h2>
            <p>Ainda não há publicações. As fontes estão sendo selecionadas antes de iniciarmos a coleta.</p>
            <p>Quando estiverem disponíveis, você encontrará aqui o conteúdo e o link para a fonte original.</p>
          </div>
        </section>
      </main>
      <SiteFooter surface="feed" />
    </div>
  );
}
