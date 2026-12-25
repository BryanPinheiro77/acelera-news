import type { Locale } from "./i18n/locales";
import { legalContact } from "./legal";

// The About page (issue #216). Every statement describes what the code does
// today: admitted feeds and source rights, the automatic check and its labels
// (ADR 0055, 0057, 0059), AI texts and translations (ADR 0058, 0064), story groups
// (ADR 0067). Revise it together with any of those.

export const aboutUpdated = "2026-12-24";

type Section = { heading: string; body: string[] };
type AboutPage = { title: string; intro: string; sections: Section[] };

export const about: Record<Locale, AboutPage> = {
  "pt-BR": {
    title: "Sobre o Acelera News",
    intro: "O Acelera News reúne, todos os dias, notícias e pesquisas de tecnologia do Brasil e do mundo, sempre com o link da fonte original. A leitura é aberta e não pede conta.",
    sections: [
      { heading: "Como as publicações entram", body: [
        "O site lê os feeds de fontes admitidas uma a uma, depois de conferir o que cada fonte permite exibir. De cada publicação, guardamos o título, o resumo disponível, a data, o idioma e o link original.",
        "Antes de aparecer, cada notícia passa por uma checagem automática feita por IA, que procura outras fontes confiáveis sobre o mesmo fato. Quando elas confirmam, a notícia aparece como “Confirmada por outras fontes”. Quando vem de um veículo reconhecido e a checagem não encontra confirmação nem contradição, aparece como “Reportada por” esse veículo, sem confirmação independente. Da mesma forma, um anúncio publicado pela própria empresa, como a OpenAI ou o Google DeepMind, aparece como “Anúncio oficial de” essa empresa.",
        "Se a checagem encontra evidência contrária, a notícia não é publicada. Se a checagem não consegue terminar, por uma falha técnica ou pelo limite de gastos, a notícia fica retida até ser checada.",
        "O site também publica registros primários: papers do arXiv e alertas do catálogo de vulnerabilidades exploradas da CISA, que vêm direto dessas fontes.",
      ] },
      { heading: "Textos e traduções por IA", body: [
        "Muitas publicações trazem um texto escrito por IA: a notícia recontada ou a explicação de um paper ou alerta de segurança. Ele é sempre identificado e traz o link de cada página usada.",
        "As traduções também são feitas por IA e identificadas, e o original continua disponível. A IA pode errar ou omitir detalhes: a fonte original é a referência.",
      ] },
      { heading: "Notícias repetidas", body: [
        "Agrupamos notícias recentes que o sistema identifica como sendo do mesmo acontecimento: o feed mostra um só card, o anúncio oficial da empresa quando ele existe ou, se não, o da primeira fonte coletada, e lista as outras em “Também em”. Cada reportagem continua com a própria página e o próprio link.",
        "A comparação é automática e prefere deixar passar uma repetição a esconder uma notícia diferente.",
      ] },
      { heading: "Correções", body: [
        `Encontrou um erro, uma tradução ruim ou uma publicação que não devia estar aqui? Escreva para ${legalContact} ou abra uma issue no GitHub do projeto, com o link da publicação. Quando o erro é confirmado, a publicação é corrigida ou retirada do site.`,
      ] },
      { heading: "Código aberto", body: [
        "O Acelera News é mantido por Bryan Pinheiro para a comunidade AceleraDev, com código aberto sob a licença MIT no GitHub.",
      ] },
    ],
  },
  en: {
    title: "About Acelera News",
    intro: "Acelera News gathers technology news and research from Brazil and around the world every day, always with a link to the original source. Reading is open and needs no account.",
    sections: [
      { heading: "How publications get in", body: [
        "The site reads the feeds of admitted sources one by one, after checking what each source allows us to show. For each publication, we keep the title, the available summary, the date, the language and the original link.",
        "Before it appears, every news item goes through an automatic AI check that looks for other trusted sources on the same fact. When they confirm it, the item shows as “Confirmed by other sources”. When it comes from a recognized outlet and the check finds neither confirmation nor contradiction, it shows as “Reported by” that outlet, without independent confirmation. Likewise, an announcement published by the company itself, such as OpenAI or Google DeepMind, shows as “Official announcement from” that company.",
        "If the check finds contrary evidence, the item is not published. If the check cannot finish, because of a technical failure or the spending limit, the item stays withheld until it is checked.",
        "The site also publishes primary records: papers from arXiv and advisories from CISA's catalog of exploited vulnerabilities, which come straight from those sources.",
      ] },
      { heading: "AI texts and translations", body: [
        "Many publications carry an AI-written text: the story retold, or an explanation of a paper or security advisory. It is always labeled and links every page used.",
        "Translations are also made by AI and labeled, and the original stays available. The AI can make mistakes or leave out details: the original source is the reference.",
      ] },
      { heading: "Repeated news", body: [
        "We group recent news that the system identifies as the same event: the feed shows a single card, the company's official announcement when there is one or otherwise the first source collected, and lists the others under “Also in”. Each report keeps its own page and link.",
        "The comparison is automatic and would rather let a repeat through than hide a different story.",
      ] },
      { heading: "Corrections", body: [
        `Found a mistake, a poor translation or a publication that should not be here? Write to ${legalContact} or open an issue on the project's GitHub, with the publication's link. When the mistake is confirmed, the publication is corrected or removed from the site.`,
      ] },
      { heading: "Open source", body: [
        "Acelera News is maintained by Bryan Pinheiro for the AceleraDev community, with open-source code under the MIT license on GitHub.",
      ] },
    ],
  },
  es: {
    title: "Sobre Acelera News",
    intro: "Acelera News reúne cada día noticias e investigaciones de tecnología de Brasil y del mundo, siempre con el enlace a la fuente original. La lectura es abierta y no pide cuenta.",
    sections: [
      { heading: "Cómo entran las publicaciones", body: [
        "El sitio lee los feeds de fuentes admitidas una por una, después de comprobar qué permite mostrar cada fuente. De cada publicación guardamos el título, el resumen disponible, la fecha, el idioma y el enlace original.",
        "Antes de aparecer, cada noticia pasa por una verificación automática hecha por IA, que busca otras fuentes confiables sobre el mismo hecho. Cuando la confirman, la noticia aparece como “Confirmada por otras fuentes”. Cuando viene de un medio reconocido y la verificación no encuentra confirmación ni contradicción, aparece como “Reportada por” ese medio, sin confirmación independiente. Del mismo modo, un anuncio publicado por la propia empresa, como OpenAI o Google DeepMind, aparece como “Anuncio oficial de” esa empresa.",
        "Si la verificación encuentra evidencia contraria, la noticia no se publica. Si la verificación no puede terminar, por una falla técnica o por el límite de gastos, la noticia queda retenida hasta ser verificada.",
        "El sitio también publica registros primarios: papers de arXiv y alertas del catálogo de vulnerabilidades explotadas de CISA, que vienen directamente de esas fuentes.",
      ] },
      { heading: "Textos y traducciones por IA", body: [
        "Muchas publicaciones traen un texto escrito por IA: la noticia contada de nuevo o la explicación de un paper o alerta de seguridad. Siempre está identificado y enlaza cada página usada.",
        "Las traducciones también las hace la IA y están identificadas, y el original sigue disponible. La IA puede equivocarse u omitir detalles: la fuente original es la referencia.",
      ] },
      { heading: "Noticias repetidas", body: [
        "Agrupamos noticias recientes que el sistema identifica como el mismo hecho: el feed muestra una sola tarjeta, el anuncio oficial de la empresa cuando existe o, si no, la de la primera fuente recopilada, y lista las demás en “También en”. Cada nota conserva su propia página y su propio enlace.",
        "La comparación es automática y prefiere dejar pasar una repetición antes que ocultar una noticia distinta.",
      ] },
      { heading: "Correcciones", body: [
        `¿Encontraste un error, una mala traducción o una publicación que no debería estar aquí? Escribe a ${legalContact} o abre un issue en el GitHub del proyecto, con el enlace de la publicación. Cuando el error se confirma, la publicación se corrige o se retira del sitio.`,
      ] },
      { heading: "Código abierto", body: [
        "Acelera News lo mantiene Bryan Pinheiro para la comunidad AceleraDev, con código abierto bajo la licencia MIT en GitHub.",
      ] },
    ],
  },
};
