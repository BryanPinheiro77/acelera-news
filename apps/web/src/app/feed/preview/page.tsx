import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { ArticleRow } from "@/components/article-feed";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import type { Article } from "@/lib/article-contract";

export const metadata: Metadata = {
  title: "Prévia visual do feed | Acelera News",
  robots: { index: false, follow: false },
};

export const dynamic = "force-dynamic";

export default function FeedPreview() {
  if (process.env.NODE_ENV !== "development") notFound();

  // Fictional development-only display fixtures, never admitted or persisted.
  const examples = [
    ["Novo modelo aberto aposta em respostas mais rápidas com menos memória", "A proposta explora maneiras de executar modelos menores em computadores pessoais, com foco em eficiência e acesso para desenvolvedores.", "pt-BR"],
    ["Uma falha em dependências reacende o debate sobre a cadeia de software", "O cenário ilustra por que acompanhar bibliotecas, revisar permissões e manter um processo de atualização faz parte da rotina de segurança.", "pt-BR"],
    ["A new database engine explores a simpler approach to local-first apps", "This fictional example illustrates how an international article appears in its original language, with clear attribution and a concise source summary.", "en"],
    ["Pesquisa investiga como avaliar respostas de IA além dos benchmarks", "Este exemplo de pesquisa apresenta uma discussão sobre contexto, qualidade de evidências e limites das métricas usadas para comparar modelos.", "pt-BR"],
    ["La comunidad de código abierto experimenta con herramientas más pequeñas", "Un ejemplo ficticio de cobertura en español sobre herramientas de desarrollo, colaboración y decisiones que simplifican el trabajo cotidiano.", "es"],
    ["Desenvolvedores testam novas formas de tornar a web mais acessível", "Navegação por teclado, contraste e carregamento progressivo entram na conversa sobre experiências mais úteis em diferentes dispositivos e conexões.", "pt-BR"],
  ];
  const items: Article[] = examples.map(([title, summary, language], index) => ({
    id: 100 - index,
    title,
    summary,
    original_url: `https://preview.invalid/example-${index + 1}`,
    original_language: language,
    source_name: "Fonte fictícia · demonstração",
    published_at: "2026-12-10T12:00:00Z",
    source_updated_at: null,
  }));

  return (
    <div className="site-shell">
      <SiteHeader active="feed" />
      <main id="main-content" className="feed-main">
        <div className="feed-heading">
          <h1>Publicações</h1>
          <p>Tecnologia do Brasil e do mundo, com acesso à fonte original.</p>
        </div>
        <p className="feed-notice" role="note"><strong>Prévia visual.</strong> Todos os títulos, textos, fontes e datas abaixo são exemplos fictícios. Os links usam um domínio de teste e não levam a notícias reais.</p>
        <section className="feed-content" aria-label="Demonstração do feed com conteúdo fictício">
          <ul className="article-list">{items.map((article) => <ArticleRow key={article.id} article={article} />)}</ul>
        </section>
      </main>
      <SiteFooter surface="feed" />
    </div>
  );
}
