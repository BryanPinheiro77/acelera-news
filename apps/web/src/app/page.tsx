import Link from "next/link";
import { getI18n } from "@/lib/i18n/server";
import { Arrow } from "@/components/arrow";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

import { LandingRecentNews } from "@/components/landing-recent-news";
import { LandingMotion } from "@/components/landing-motion";

const coverage = [
  { name: "coverageAI", detail: "coverageAIDetail" },
  { name: "coverageDev", detail: "coverageDevDetail" },
  { name: "coverageSecurity", detail: "coverageSecurityDetail" },
  { name: "coverageBusiness", detail: "coverageBusinessDetail" },
] as const;

export default async function Home() {
  const { messages: m } = await getI18n();
  return (
    <div className="site-shell landing-page">
      <LandingMotion />
      <SiteHeader active="project" />
      <main id="main-content">
        <section className="landing-hero" aria-labelledby="hero-title">
          <div className="hero-copy">
            <h1 id="hero-title"><span data-hero-reveal>{m.heroFirst}</span><span data-hero-reveal>{m.heroSecond}</span><span data-hero-reveal className="hero-accent">{m.heroAccent}</span></h1>
            <p data-hero-reveal className="hero-description">
              {m.heroDescription}
            </p>
            <div data-hero-reveal className="hero-actions">
              <a className="text-link" href="#project">{m.discoverProject}</a>
            </div>
            <p data-hero-reveal className="availability">{m.construction}</p>
          </div>
          <div data-landing-reveal className="cover-stage">
          <div className="editorial-cover" aria-label={m.coverLabel}>
            <div className="cover-top"><span>{m.coverRegion}</span><span>ACELERA NEWS</span></div>
            <div className="cover-title" aria-hidden="true">TECH<br /><span>{m.coverMiddle}</span><br />{m.coverLast}</div>
            <div className="cover-bottom"><span>{m.coverFirstLine}</span><span>{m.coverSecondLine}</span></div>
          </div>
          </div>
        </section>

        <section id="project" className="project-section" aria-labelledby="project-title">
          <div data-landing-reveal className="section-intro">
            <h2 id="project-title">{m.projectFirst}<br /><span>{m.projectAccent}</span></h2>
            <p>
              {m.projectDescription}
            </p>
          </div>
          <div className="landing-editions">
            <article data-landing-reveal>
              <h3>{m.news}</h3>
              <p>{m.landingNewsDescription}</p>
              <Link className="text-link accent-link" href="/feed">{m.landingReadNews} <Arrow /></Link>
            </article>
            <article data-landing-reveal>
              <h3>{m.papers}</h3>
              <p>{m.landingPapersDescription}</p>
              <Link className="text-link accent-link" href="/papers">{m.landingExplorePapers} <Arrow /></Link>
            </article>
          </div>
          <div className="coverage-layout">
            <div data-landing-reveal className="coverage-note">
              <p>{m.coverageFirst}<br />{m.coverageSecond}</p>
              <span className="small-note">{m.coverageNote}</span>
            </div>
            <ul className="coverage-list">
              {coverage.map((topic) => (
                <li data-landing-reveal key={topic.name}><h3>{m[topic.name]}</h3><p>{m[topic.detail]}</p></li>
              ))}
            </ul>
          </div>
        </section>

        <LandingRecentNews />

        <section id="reading" className="reading-section" aria-labelledby="reading-title">
          <div data-landing-reveal>
            <h2 id="reading-title" tabIndex={-1}>{m.readingFirst}<br />{m.readingSecond}</h2>
            <p className="reading-intro">{m.landingReadingIntro}</p>
            <Link className="text-link accent-link" href="/feed">{m.explore} <Arrow /></Link>
          </div>
          <div className="reading-details">
            <dl className="reading-principles">
              <div data-landing-reveal><dt>{m.landingSourceTitle}</dt><dd>{m.landingSourceDetail}</dd></div>
              <div data-landing-reveal><dt>{m.landingTopicsTitle}</dt><dd>{m.landingTopicsDetail}</dd></div>
              <div data-landing-reveal><dt>{m.landingLanguagesTitle}</dt><dd>{m.landingLanguagesDetail}</dd></div>
            </dl>
          </div>
        </section>

        <section className="landing-questions" aria-labelledby="questions-title">
          <h2 data-landing-reveal id="questions-title">{m.landingQuestionsTitle}</h2>
          <div>
            {(["Account", "Content", "Next"] as const).map((question) => <details data-landing-reveal key={question}>
              <summary>{m[`landingQuestion${question}`]}<span aria-hidden="true" className="question-mark">+</span></summary>
              <p>{m[`landingAnswer${question}`]}</p>
            </details>)}
          </div>
        </section>

        <section data-landing-reveal className="closing-section" aria-labelledby="closing-title">
          <div><h2 id="closing-title">{m.closingFirst}<br /><span>{m.closingSecond}</span></h2></div>
          <Link className="button-primary" href="/feed">{m.goFeed} <Arrow /></Link>
        </section>
      </main>
      <SiteFooter />
    </div>
  );
}
