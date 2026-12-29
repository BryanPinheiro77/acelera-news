import "@fontsource/oswald/700.css";
import "@fontsource/libre-caslon-text/400.css";
import "@fontsource/libre-caslon-text/400-italic.css";
import "@fontsource/libre-caslon-text/700.css";
import type { Messages } from "@/lib/i18n/messages";
import { LandingWalkthroughFlip } from "./landing-walkthrough-flip";
import { LandingWalkthroughMotion } from "./landing-walkthrough-motion";
import marks from "@/lib/brand-marks.json";

const steps = ["Choose", "Read", "Context"] as const;

// An open newspaper. DOM order is the reading order: each step's story (left
// page) beside its interface printed as a photograph (right page). Without
// motion the spreads lie flat; with motion, each middle sheet turns on the
// fold: its front is a right-hand page, its back the next story. Phones show
// one page at a time instead, each turning over its left edge as they scroll.
// Contains no publication data.
// Screenshots of the development preview feed (fictional, labeled content),
// cropped to the one element each step is about.
const prints = [
  { src: "/landing/step-choose.jpg", width: 1640, height: 1426, mobile: { src: "/landing/step-choose-mobile.jpg", width: 1170, height: 1480 } },
  { src: "/landing/step-read.jpg", width: 1440, height: 1252, mobile: { src: "/landing/step-read-mobile.jpg", width: 1170, height: 1896 } },
  { src: "/landing/step-context.jpg", width: 1640, height: 1426, mobile: { src: "/landing/step-context-mobile.jpg", width: 1170, height: 1770 } },
];
// Below a large desktop the page is too narrow for a desktop screenshot to be
// legible, so phones, tablets and small laptops get the phone layout instead.
const mobilePrints = "(max-width: 1279px), (max-height: 799px)";

export function LandingWalkthrough({ messages: m }: { messages: Messages }) {
  const quotes = [m.landingDemoSelection, m.landingDemoReadCue, m.landingDemoOriginalValue];
  // Print density comes from the landing's own copy, repeated here as page
  // furniture and hidden from assistive technology to avoid reading it twice.
  const briefs = [
    [[m.coverageAI, m.coverageAIDetail], [m.coverageDev, m.coverageDevDetail]],
    [[m.coverageSecurity, m.coverageSecurityDetail], [m.coverageScience, m.coverageScienceDetail]],
    [[m.news, m.landingNewsDescription], [m.papers, m.landingPapersDescription]],
  ];
  const columns = [
    [m.coverageFirst, m.landingPremise],
    [m.coverageSecond, m.projectDescription],
    [m.landingDirectionTitle, m.landingDirectionIntro],
  ];
  const storyPage = (index: number) => {
    const step = steps[index];
    return (
      <article className="paper-page paper-left" aria-labelledby={`paper-story-${index}`}>
        <div className="paper-masthead" aria-hidden="true">Acelera News</div>
        <p className="paper-issue"><span aria-hidden="true">✱</span>{m.landingDemoStep.replace("{n}", String(index + 1))}<span aria-hidden="true">✱</span></p>
        <h4 id={`paper-story-${index}`} className="paper-headline">{m[`landingDemo${step}`]}</h4>
        <p className="paper-body">{m[`landingDemo${step}Detail`]}</p>
        <p className="paper-quote" aria-hidden="true">“{quotes[index]}”</p>
        <div className="paper-briefs" aria-hidden="true">
          {briefs[index].map(([title, text]) => <div key={title}><strong>{title}</strong><p>{text}</p></div>)}
        </div>
      </article>
    );
  };
  const printPage = (index: number) => {
    const caption = m[`landingDemo${steps[index]}Caption`];
    return (
      <div className="paper-page paper-right">
        <div className="paper-header" aria-hidden="true"><span>Acelera News</span><span>{index * 2 + 3}</span></div>
        {/* A plain <picture>: next/image adds wrappers the bending copies would clone. */}
        <picture className="paper-picture">
          <source media={mobilePrints} srcSet={prints[index].mobile.src} width={prints[index].mobile.width} height={prints[index].mobile.height} />
          <img className="paper-shot" src={prints[index].src} alt={caption} width={prints[index].width} height={prints[index].height} loading="lazy" decoding="async" />
        </picture>
        <p className="paper-caption" aria-hidden="true"><b>Fig. 0{index + 1}</b>{caption}</p>
        <div className="paper-column" aria-hidden="true"><strong>{columns[index][0]}</strong><p>{columns[index][1]}</p></div>
      </div>
    );
  };
  // The folded paper's front page: what this edition holds, page by page.
  const frontPage = (
    <div className="paper-page paper-right paper-front-page">
      <div className="paper-masthead" aria-hidden="true">Acelera News</div>
      <div className="paper-issue" aria-hidden="true"><span>{m.coverRegion}</span><span>✱</span><span>{m.paperFrontEdition}</span></div>
      <h4 className="paper-front-headline">{m.paperFrontHeadline}</h4>
      <p className="paper-front-standfirst">{m.paperFrontStandfirst}</p>
      <div className="paper-front-seal" aria-hidden="true"><svg viewBox="0 0 40 40"><path d={marks["electric-n"]} fill="currentColor" /></svg></div>
      <div className="paper-front-index">
        <strong>{m.paperFrontIndex}</strong>
        <ol>{steps.map((step, index) => <li key={step}><span>{m[`landingDemo${step}`]}</span><span aria-hidden="true">{index * 2 + 2}</span></li>)}</ol>
      </div>
    </div>
  );
  return (
    <section id="reading" className="landing-walkthrough" aria-labelledby="walkthrough-title">
      <LandingWalkthroughMotion />
      <LandingWalkthroughFlip />
      <div className="paper-track">
        <div className="paper-stage">
        {/* The heading is pinned with the paper so the section keeps its title while the pages turn. */}
        <div data-landing-reveal className="walkthrough-intro">
          <h3 id="walkthrough-title">{m.landingWalkthroughTitle}</h3>
          <p>{m.landingWalkthroughIntro}</p>
        </div>
        <figure className="walkthrough-screen">
          <div className="paper-book">
            <span className="paper-cast paper-cast-left" aria-hidden="true" />
            <span className="paper-cast paper-cast-right" aria-hidden="true" />
            <div className="paper-leaf">{frontPage}{storyPage(0)}</div>
            <div className="paper-leaf">{printPage(0)}{storyPage(1)}</div>
            <div className="paper-leaf">{printPage(1)}{storyPage(2)}</div>
            {printPage(2)}
          </div>
          <figcaption className="sr-only">{m.landingDemoNotice}</figcaption>
        </figure>
        <p className="paper-hint" aria-hidden="true">{m.landingDemoTurnHint}</p>
        </div>
      </div>
    </section>
  );
}
