import type { PreviewArticle, PreviewText } from "@/lib/preview-reading";
import type { Locale } from "@/lib/i18n/locales";

// Fictional copy prepared for visual review. No publisher, translation service,
// database or Go runtime is called. The development-only route owns this import.
const examples: { original: Locale; topics: string[]; type: "news" | "paper"; variants: Record<Locale, PreviewText> }[] = [
  {
    original: "pt-BR", topics: ["IA"], type: "news",
    variants: {
      "pt-BR": { title: "Novo modelo aberto aposta em respostas mais rápidas com menos memória", summary: "A proposta explora maneiras de executar modelos menores em computadores pessoais, com foco em eficiência e acesso para desenvolvedores." },
      en: { title: "New open model aims for faster responses with less memory", summary: "The proposal explores ways to run smaller models on personal computers, focusing on efficiency and access for developers." },
      es: { title: "Un nuevo modelo abierto busca respuestas más rápidas con menos memoria", summary: "La propuesta explora formas de ejecutar modelos más pequeños en ordenadores personales, con énfasis en la eficiencia y el acceso para desarrolladores." },
    },
  },
  {
    original: "pt-BR", topics: ["Segurança", "Desenvolvimento"], type: "news",
    variants: {
      "pt-BR": { title: "Uma falha em dependências reacende o debate sobre a cadeia de software", summary: "O cenário ilustra por que acompanhar bibliotecas, revisar permissões e manter um processo de atualização faz parte da rotina de segurança." },
      en: { title: "A dependency flaw renews the debate over the software supply chain", summary: "The scenario illustrates why tracking libraries, reviewing permissions and maintaining an update process are part of everyday security work." },
      es: { title: "Un fallo en las dependencias reabre el debate sobre la cadena de software", summary: "El escenario muestra por qué seguir las bibliotecas, revisar los permisos y mantener un proceso de actualización forman parte del trabajo cotidiano de seguridad." },
    },
  },
  {
    original: "en", topics: ["Desenvolvimento"], type: "news",
    variants: {
      "pt-BR": { title: "Novo mecanismo de banco de dados explora uma abordagem mais simples para aplicações local-first", summary: "Este exemplo fictício mostra como uma publicação internacional pode ser apresentada em português, com atribuição clara e um resumo conciso da fonte." },
      en: { title: "A new database engine explores a simpler approach to local-first apps", summary: "This fictional example illustrates how an international article can be presented with clear attribution and a concise source summary." },
      es: { title: "Un nuevo motor de base de datos explora un enfoque más sencillo para aplicaciones local-first", summary: "Este ejemplo ficticio muestra cómo una publicación internacional puede presentarse en español, con una atribución clara y un resumen conciso de la fuente." },
    },
  },
  {
    original: "pt-BR", topics: ["IA", "Ciência"], type: "paper",
    variants: {
      "pt-BR": { title: "Pesquisa investiga como avaliar respostas de IA além dos benchmarks", summary: "Este exemplo de pesquisa apresenta uma discussão sobre contexto, qualidade de evidências e limites das métricas usadas para comparar modelos." },
      en: { title: "Research explores how to evaluate AI responses beyond benchmarks", summary: "This research example discusses context, evidence quality and the limits of metrics used to compare models." },
      es: { title: "Una investigación explora cómo evaluar respuestas de IA más allá de los benchmarks", summary: "Este ejemplo de investigación aborda el contexto, la calidad de las pruebas y los límites de las métricas utilizadas para comparar modelos." },
    },
  },
  {
    original: "es", topics: ["Open source", "Desenvolvimento"], type: "news",
    variants: {
      "pt-BR": { title: "A comunidade de código aberto experimenta ferramentas menores", summary: "Um exemplo fictício de cobertura sobre ferramentas de desenvolvimento, colaboração e decisões que simplificam o trabalho cotidiano." },
      en: { title: "The open-source community experiments with smaller tools", summary: "A fictional coverage example about development tools, collaboration and decisions that simplify everyday work." },
      es: { title: "La comunidad de código abierto experimenta con herramientas más pequeñas", summary: "Un ejemplo ficticio de cobertura sobre herramientas de desarrollo, colaboración y decisiones que simplifican el trabajo cotidiano." },
    },
  },
  {
    original: "pt-BR", topics: ["Web", "Desenvolvimento"], type: "news",
    variants: {
      "pt-BR": { title: "Desenvolvedores testam novas formas de tornar a web mais acessível", summary: "Navegação por teclado, contraste e carregamento progressivo entram na conversa sobre experiências mais úteis em diferentes dispositivos e conexões." },
      en: { title: "Developers test new ways to make the web more accessible", summary: "Keyboard navigation, contrast and progressive loading are part of the discussion about more useful experiences across devices and connections." },
      es: { title: "Los desarrolladores prueban nuevas formas de hacer la web más accesible", summary: "La navegación por teclado, el contraste y la carga progresiva forman parte del debate sobre experiencias más útiles en distintos dispositivos y conexiones." },
    },
  },
];

export const previewArticles: PreviewArticle[] = examples.map((example, index) => ({
  id: 100 - index,
  ...example.variants[example.original],
  original_url: `https://preview.invalid/example-${index + 1}`,
  original_language: example.original,
  source_name: "Fictional source — development preview",
  published_at: "2026-12-10T12:00:00Z",
  source_updated_at: null,
  previewTopics: example.topics,
  previewContentType: example.type,
  previewVariants: example.variants,
  ...(example.type !== "paper" ? {} : { previewResearch: {
    id: "synthetic-preview", version: 2, authors: ["Autoria fictícia"], creator: "Autoria fictícia", categories: ["cs.AI", "cs.SE"],
    license_url: "", announced_at: null, review_status: "unknown" as const,
    abstract: "Este abstract é fictício e serve apenas para demonstrar a leitura de pesquisas dentro do Acelera News. Não descreve um estudo real, não apresenta resultados científicos e não foi coletado do arXiv.\n\nA leitura mantém o texto original separado do resumo curto mostrado no card. Assim, quem abre uma pesquisa pode acompanhar o contexto sem confundir o abstract com o artigo completo. Autoria, categorias e versão aparecem como dados da fonte; nenhum deles comprova revisão por pares.\n\nQuando houver uma tradução permitida do título e do resumo curto, ela terá seu próprio rótulo. O abstract original não será apresentado como se tivesse sido traduzido junto. Este exemplo não usa serviços de IA, PDFs ou conteúdo de terceiros.",
  } }),
}));
