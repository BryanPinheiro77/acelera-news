import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { FeedPreviewContent, type PreviewArticle } from "@/components/feed-preview-content";
import { SiteFooter } from "@/components/site-footer";
import { getI18n } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const { messages: m } = await getI18n();
  return { title: `${m.preview} | Acelera News`, robots: { index: false, follow: false } };
}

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
  const topics = [["IA"], ["Segurança", "Desenvolvimento"], ["Desenvolvimento"], ["IA", "Ciência"], ["Open source", "Desenvolvimento"], ["Web", "Desenvolvimento"]];
  const items: PreviewArticle[] = examples.map(([title, summary, language], index) => ({
    id: 100 - index,
    title,
    summary,
    original_url: `https://preview.invalid/example-${index + 1}`,
    original_language: language,
    source_name: "Fonte fictícia · demonstração",
    published_at: "2026-12-10T12:00:00Z",
    source_updated_at: null,
    previewTopics: topics[index],
    previewContentType: index === 3 ? "paper" : "news",
  }));

  return (
    <div className="site-shell">
      <FeedPreviewContent items={items} />
      <SiteFooter surface="feed" />
    </div>
  );
}
