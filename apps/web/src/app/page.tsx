import Image from "next/image";
import Link from "next/link";
import newsStack from "../../public/brand/og-news-stack.png";
import { Arrow } from "@/components/arrow";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

const coverage = [
  { name: "Inteligência artificial", detail: "Modelos, ferramentas e aplicações." },
  { name: "Desenvolvimento", detail: "Linguagens, software e ferramentas." },
  { name: "Cibersegurança", detail: "Privacidade, vulnerabilidades e proteção." },
  { name: "Mercado tech", detail: "Empresas, produtos e negócios." },
];

export default function Home() {
  return (
    <div className="site-shell">
      <SiteHeader active="project" />
      <main id="main-content">
        <section className="landing-hero" aria-labelledby="hero-title">
          <div className="hero-copy">
            <h1 id="hero-title">O mundo tech<br />não espera.<br /><span>Acompanhe.</span></h1>
            <p className="hero-description">
              Notícias e pesquisas do Brasil e do mundo,
              com o caminho aberto até a fonte.
            </p>
            <div className="hero-actions">
              <a className="text-link" href="#project">Conhecer o projeto</a>
            </div>
            <p className="availability">Em construção. Primeiras fontes em preparação.</p>
          </div>
          <figure className="editorial-cover" aria-hidden="true">
            <Image className="cover-art" src={newsStack} alt="" sizes="(max-width: 700px) 90vw, (max-width: 1000px) 42vw, 480px" loading="eager" fetchPriority="high" />
            <figcaption className="cover-caption"><span>Brasil + mundo</span><span>Fontes em primeiro lugar.</span></figcaption>
          </figure>
        </section>

        <section id="project" className="project-section" aria-labelledby="project-title">
          <div className="section-intro">
            <h2 id="project-title">Menos abas abertas.<br /><span>Mais contexto.</span></h2>
            <p>
              Um projeto de estudo para reunir perspectivas sobre tecnologia.
              Para quem quer aprender, construir e acompanhar o que vem pela frente.
            </p>
          </div>
          <div className="coverage-layout">
            <div className="coverage-note">
              <p>Da pesquisa ao produto.<br />Do Brasil para o mundo.</p>
              <span className="small-note">Notícias, lançamentos e papers.
                Assuntos que se cruzam.</span>
            </div>
            <ul className="coverage-list">
              {coverage.map((topic) => (
                <li key={topic.name}><h3>{topic.name}</h3><p>{topic.detail}</p></li>
              ))}
            </ul>
          </div>
        </section>

        <section id="reading" className="reading-section" aria-labelledby="reading-title">
          <h2 id="reading-title">A leitura é sua.<br />A origem também importa.</h2>
          <div className="reading-details">
            <p>Em breve: feed aberto, com fonte, data disponível e link original.</p>
            <p>Artigos no idioma original. Tradução opcional e identificada está nos planos.</p>
            <Link className="text-link accent-link" href="/feed">Explorar o feed <Arrow /></Link>
          </div>
        </section>

        <section className="closing-section" aria-labelledby="closing-title">
          <div><h2 id="closing-title">Da comunidade.<br /><span>Para a sua próxima ideia.</span></h2><p>Uma iniciativa independente para a comunidade AceleraDev.</p></div>
          <Link className="button-primary" href="/feed">Ir para o feed <Arrow /></Link>
        </section>
      </main>
      <SiteFooter />
    </div>
  );
}
