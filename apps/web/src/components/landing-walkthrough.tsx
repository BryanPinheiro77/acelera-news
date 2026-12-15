import { Arrow } from "./arrow";
import type { Messages } from "@/lib/i18n/messages";
import { LandingWalkthroughMotion } from "./landing-walkthrough-motion";

// Native radios keep the explanatory walkthrough usable without JavaScript.
// This contains no publication data and never calls the article API.
export function LandingWalkthrough({ messages: m }: { messages: Messages }) {
  return (
    <section className="landing-walkthrough" aria-labelledby="walkthrough-title">
      <LandingWalkthroughMotion />
      <div data-landing-reveal className="walkthrough-intro">
        <h3 id="walkthrough-title">{m.landingWalkthroughTitle}</h3>
        <p>{m.landingWalkthroughIntro}</p>
      </div>
      <div className="walkthrough-layout" data-landing-reveal>
        <fieldset className="walkthrough-steps">
          <legend>{m.landingDemoNavigation}</legend>
          {(["Choose", "Read", "Context"] as const).map((step, index) => (
            <label key={step} htmlFor={`demo-${step}`}>
              <input type="radio" name="landing-walkthrough" id={`demo-${step}`} defaultChecked={index === 0} />
              <span className="walkthrough-step-number" aria-hidden="true">0{index + 1}</span>
              <span><strong>{m[`landingDemo${step}`]}</strong><span className="walkthrough-step-detail">{m[`landingDemo${step}Detail`]}</span></span>
            </label>
          ))}
        </fieldset>
        <figure className="walkthrough-screen">
          <figcaption>{m.landingDemoNotice}</figcaption>
          <div className="demo-screen-header"><span className="demo-brand">acelera news</span><span>{m.landingDemoOpen}</span></div>
          <div className="demo-state-heading">
            <span className="demo-state-choose"><b>01 / 03</b>{m.landingDemoChoose}</span>
            <span className="demo-state-read"><b>02 / 03</b>{m.landingDemoRead}</span>
            <span className="demo-state-context"><b>03 / 03</b>{m.landingDemoContext}</span>
          </div>
          <div className="demo-panels">
          <div className="demo-panel demo-choose">
            <div className="demo-areas"><strong>{m.news}</strong><span>{m.papers}</span></div>
            <p className="demo-caption">{m.landingDemoSelection}</p>
            <div className="demo-topics"><span>{m.coverageAI}</span><span>{m.coverageSecurity}</span></div>
            <div className="demo-publication"><span>{m.landingDemoMetadata}</span><h4>{m.landingDemoTitle}</h4><p>{m.landingDemoSummary}</p><span className="demo-reading-cue">{m.landingDemoReadCue} <Arrow /></span></div>
          </div>
          <div className="demo-panel demo-read">
            <span className="demo-caption">{m.landingDemoReader}</span>
            <h4>{m.landingDemoTitle}</h4>
            <p className="demo-attribution">{m.landingDemoMetadata}</p>
            <div className="demo-prose"><p>{m.landingDemoBody}</p><p>{m.landingDemoBodyLimit}</p></div>
          </div>
          <div className="demo-panel demo-context">
            <h4>{m.landingDemoContextHeading}</h4>
            <dl>
              <div><dt>{m.landingDemoSourceLabel}</dt><dd>{m.landingDemoSourceValue}</dd></div>
              <div><dt>{m.landingDemoLanguageLabel}</dt><dd>{m.landingDemoLanguageValue}</dd></div>
              <div><dt>{m.landingDemoOriginalLabel}</dt><dd>{m.landingDemoOriginalValue}</dd></div>
            </dl>
            <p className="demo-caption">{m.landingDemoTranslationLimit}</p>
          </div>
          </div>
        </figure>
      </div>
    </section>
  );
}
