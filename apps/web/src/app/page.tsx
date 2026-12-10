import Link from "next/link";
import { Arrow } from "@/components/arrow";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

const coverage = [
  { name: "Inteligência artificial", detail: "Modelos, ferramentas e novas possibilidades." },
  { name: "Desenvolvimento", detail: "Linguagens, software e quem está construindo." },
  { name: "Cibersegurança", detail: "Privacidade, vulnerabilidades e proteção." },
  { name: "Mercado tech", detail: "Empresas, produtos e movimentos do setor." },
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
              Um ponto de encontro com a tecnologia do Brasil e do mundo.
              Notícias, pesquisas e novidades, com o caminho aberto até a fonte.
            </p>
            <div className="hero-actions">
              <a className="text-link" href="#project">Conhecer o projeto</a>
            </div>
            <p className="availability">Em construção. As primeiras fontes ainda estão sendo preparadas.</p>
          </div>
          <div className="editorial-cover" aria-label="Acelera News: tecnologia, pesquisa e mercado">
            <div className="cover-top"><span>BRASIL + MUNDO</span><span>ACELERA NEWS</span></div>
            <div className="cover-title" aria-hidden="true">TECH<br /><span>EM</span><br />PAUTA<span className="cover-period">.</span></div>
            <div className="cover-bottom"><span>Ideias que viram assunto.</span><span>Fontes que abrem caminhos.</span></div>
          </div>
        </section>

        <section id="project" className="project-section" aria-labelledby="project-title">
          <div className="section-intro">
            <h2 id="project-title">Menos abas abertas.<br /><span>Mais contexto.</span></h2>
            <p>
              O Acelera News está nascendo para reunir diferentes perspectivas sobre tecnologia
              em um só lugar. Um projeto de estudo, feito para quem quer aprender,
              construir e acompanhar o que vem pela frente.
            </p>
          </div>
          <div className="coverage-layout">
            <div className="coverage-note">
              <span className="section-label">O que queremos acompanhar</span>
              <p>Da pesquisa ao produto.<br />Do Brasil para o mundo.</p>
              <span className="small-note">Notícias, artigos, lançamentos e papers.<br />Assuntos que se cruzam.</span>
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
            <p>Estamos preparando um feed aberto, com fonte, data disponível e link original em cada publicação.</p>
            <p>O conteúdo mantém seu idioma original. A tradução opcional está no plano e será identificada quando estiver disponível.</p>
            <Link className="text-link accent-link" href="/feed">Conheça o espaço de leitura <Arrow /></Link>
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
