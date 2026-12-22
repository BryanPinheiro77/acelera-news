import Link from "next/link";
import { getI18n } from "@/lib/i18n/server";
import { Arrow } from "@/components/arrow";
import { CheckIcon } from "@radix-ui/react-icons";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

import { LandingRecentNews } from "@/components/landing-recent-news";
import { LandingMotion } from "@/components/landing-motion";
import { LandingSmoothScroll } from "@/components/landing-smooth-scroll";
import { LandingWalkthrough } from "@/components/landing-walkthrough";
import { NewsletterForm } from "@/components/newsletter-form";

const coverage = [
  { name: "coverageAI", detail: "coverageAIDetail" },
  { name: "coverageDev", detail: "coverageDevDetail" },
  { name: "coverageSecurity", detail: "coverageSecurityDetail" },
  { name: "coverageScience", detail: "coverageScienceDetail" },
  { name: "coverageOpenSource", detail: "coverageOpenSourceDetail" },
  { name: "coverageWeb", detail: "coverageWebDetail" },
] as const;

export default async function Home() {
  const { messages: m } = await getI18n();
  return (
    <div className="site-shell landing-page">
      <LandingMotion />
      <LandingSmoothScroll />
      <SiteHeader active="project" />
      <main id="main-content">
        <section className="landing-hero" aria-labelledby="hero-title">
          <div className="hero-copy">
            <h1 id="hero-title"><span data-hero-reveal>{m.heroFirst}</span><span data-hero-reveal>{m.heroSecond}</span><span data-hero-reveal className="hero-accent">{m.heroAccent}</span></h1>
            <p data-hero-reveal className="hero-description">
              {m.heroDescription}
            </p>
            <div data-hero-reveal className="hero-actions">
              <Link className="button-primary" href="/feed">{m.heroFeed} <Arrow /></Link>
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

        {/* Problem first, then the turn: the reader recognizes the pain before the product. */}
        <section className="landing-why" aria-labelledby="why-title">
          <div data-landing-reveal data-reveal="slide-left" className="why-problem">
            <h2 id="why-title">{m.whyProblemTitle}</h2>
            <ol>{(["Late", "Language", "Alert"] as const).map((key) => <li key={key}>{m[`whyProblem${key}`]}</li>)}</ol>
          </div>
          <div data-landing-reveal data-reveal="slide-right" className="why-solution">
            <h2>{m.whySolutionTitle}</h2>
            <ul>{(["OnePlace", "Translation", "Alerts", "Checked"] as const).map((key) => <li key={key}><CheckIcon aria-hidden="true" />{m[`whySolution${key}`]}</li>)}</ul>
          </div>
        </section>

        <section className="landing-audience" aria-labelledby="audience-title">
          <h2 data-landing-reveal id="audience-title">{m.audienceTitle}</h2>
          <ul>{(["Dev", "Security", "Research", "Lead"] as const).map((key) => <li data-landing-reveal data-reveal="wipe-x" key={key}><h3>{m[`audience${key}`]}</h3><p>{m[`audience${key}Detail`]}</p></li>)}</ul>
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
                <li data-landing-reveal data-reveal="zoom" key={topic.name}><h3>{m[topic.name]}</h3><p>{m[topic.detail]}</p></li>
              ))}
            </ul>
          </div>
          </div>
          <LandingWalkthrough messages={m} />
        </section>

        <LandingRecentNews />

        <section id="pace" className="reading-section" aria-labelledby="pace-title">
          <div className="reading-controls" data-landing-reveal data-reveal="zoom">
            <div><h2 id="pace-title" tabIndex={-1}>{m.landingControlTitle}</h2><p>{m.landingControlDetail}</p></div>
            <div className="reading-control-example"><small>{m.landingUpdateLabel}</small><span>{m.landingUpdateExample}</span><strong>{m.landingUpdateAction}</strong></div>
          </div>
        </section>

        <section className="landing-direction" aria-labelledby="direction-title">
          <div data-landing-reveal><h2 id="direction-title">{m.landingDirectionTitle}</h2><p>{m.landingDirectionIntro}</p></div>
          <dl>
            <div data-landing-reveal data-reveal="slide-left"><dt>{m.landingAvailableTitle}</dt><dd>{m.landingAvailableDetail}</dd></div>
            <div data-landing-reveal data-reveal="slide-right"><dt>{m.landingPlannedTitle}</dt><dd>{m.landingPlannedDetail}</dd></div>
          </dl>
        </section>

        <section className="landing-questions" aria-labelledby="questions-title">
          <h2 data-landing-reveal id="questions-title">{m.landingQuestionsTitle}</h2>
          <div>
            {(["Account", "Content", "Sources", "Checking", "Language", "Next"] as const).map((question) => <details data-landing-reveal data-reveal="slide-left" key={question}>
              <summary>{m[`landingQuestion${question}`]}<span aria-hidden="true" className="question-mark">+</span></summary>
              <p>{m[`landingAnswer${question}`]}</p>
            </details>)}
          </div>
        </section>

        <section id="newsletter" className="landing-newsletter" aria-labelledby="landing-newsletter-title">
          <div data-landing-reveal><h2 id="landing-newsletter-title">{m.newsletterTitle}</h2><p>{m.newsletterIntro}</p><p>{m.newsletterSchedule}</p></div>
          <div data-landing-reveal><NewsletterForm /></div>
        </section>

        <section data-landing-reveal data-reveal="zoom" className="closing-section" aria-labelledby="closing-title">
          <div><h2 id="closing-title">{m.closingFirst}<br /><span>{m.closingSecond}</span></h2></div>
          <Link className="button-primary" href="/feed">{m.goFeed} <Arrow /></Link>
        </section>
      </main>
      <SiteFooter />
    </div>
  );
}
