import Link from "next/link";
import { getI18n } from "@/lib/i18n/server";
import { Arrow } from "@/components/arrow";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

import { LandingRecentNews } from "@/components/landing-recent-news";
import { LandingMotion } from "@/components/landing-motion";
import { LandingWalkthrough } from "@/components/landing-walkthrough";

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
            <div className="cover-paper">
            <div data-cover-part="masthead" className="cover-top"><span>{m.coverRegion}</span><span>ACELERA NEWS</span></div>
            <div className="cover-title" aria-hidden="true">
              <span className="cover-line"><span data-cover-part="title">TECH</span></span>
              <span className="cover-line"><span data-cover-part="title" className="cover-word-middle">{m.coverMiddle}</span></span>
              <span className="cover-line"><span data-cover-part="title">{m.coverLast}</span></span>
            </div>
            <div data-cover-part="footer" className="cover-bottom"><span>{m.coverFirstLine}</span><span>{m.coverSecondLine}</span></div>
            </div>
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
          <p data-landing-reveal className="project-premise">{m.landingPremise}</p>
          <div className="landing-discovery">
          <div className="landing-editions">
            <article data-landing-reveal>
              <h3><Link className="edition-link" href="/feed">{m.news} <Arrow /></Link></h3>
              <p>{m.landingNewsDescription}</p>
            </article>
            <article data-landing-reveal>
              <h3><Link className="edition-link" href="/papers">{m.papers} <Arrow /></Link></h3>
              <p>{m.landingPapersDescription}</p>
            </article>
          </div>
          <div className="coverage-layout">
            <div data-landing-reveal className="coverage-note">
              <h3>{m.landingCoverageTitle}</h3>
            </div>
            <ul className="coverage-list">
              {coverage.map((topic) => (
                <li data-landing-reveal key={topic.name}><h3>{m[topic.name]}</h3><p>{m[topic.detail]}</p></li>
              ))}
            </ul>
          </div>
          </div>
          <LandingWalkthrough messages={m} />
        </section>

        <LandingRecentNews />

        <section id="reading" className="reading-section" aria-labelledby="reading-title">
          <div data-landing-reveal className="reading-overview">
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
          <div className="reading-controls" data-landing-reveal>
            <div><h3>{m.landingControlTitle}</h3><p>{m.landingControlDetail}</p></div>
            <div className="reading-control-example"><small>{m.landingUpdateLabel}</small><span>{m.landingUpdateExample}</span><strong>{m.landingUpdateAction}</strong></div>
          </div>
        </section>

        <section className="landing-direction" aria-labelledby="direction-title">
          <div data-landing-reveal><h2 id="direction-title">{m.landingDirectionTitle}</h2><p>{m.landingDirectionIntro}</p></div>
          <dl>
            <div data-landing-reveal><dt>{m.landingAvailableTitle}</dt><dd>{m.landingAvailableDetail}</dd></div>
            <div data-landing-reveal><dt>{m.landingPlannedTitle}</dt><dd>{m.landingPlannedDetail}</dd></div>
          </dl>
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
