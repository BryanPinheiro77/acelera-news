"use client";

import { plainMath } from "@/lib/tex";
import Link from "next/link";
import { Fragment, useEffect, useRef, useState, type RefObject } from "react";
import { ArrowLeftIcon, ArrowTopRightIcon, ChevronDownIcon, ClockIcon } from "@radix-ui/react-icons";
import { useI18n } from "./i18n-provider";
import { AlsoInSources } from "./also-in";
import { RelatedStories } from "./related-stories";
import { ShareArticle } from "./share-article";
import { languageName } from "@/lib/i18n/language-names";
import { useReadingPreferences, type ArticleChoice } from "./reading-preferences";
import { locales, type Locale } from "@/lib/i18n/locales";
import { parseReading, relatedSelection, type AdvisoryReading, type ArticleBody, type ReadingDocument } from "@/lib/reading-contract";
import type { Messages } from "@/lib/i18n/messages";

export function ArticleReader({ id, shareURL }: { id: number; shareURL?: string }) {
  const { locale } = useI18n();
  const { choices, choose } = useReadingPreferences();
  const choice = choices[id];
  const restoreFocusRef = useRef<Locale | null>(null);
  return <ReadingRequest key={`${id}:${locale}:${choice ?? "platform"}`} id={id} shareURL={shareURL} choice={choice} restoreFocusRef={restoreFocusRef} choose={(value) => { if (value !== choice) restoreFocusRef.current = locale; choose(id, value); }} />;
}

function ReadingRequest({ id, shareURL, choice, choose, restoreFocusRef }: { id: number; shareURL?: string; choice?: ArticleChoice; restoreFocusRef: RefObject<Locale | null>; choose: (value?: ArticleChoice) => void }) {
  const { messages: m } = useI18n();
  const [result, setResult] = useState<ReadingDocument | "error" | "not_found" | null>(null);
  const [attempt, setAttempt] = useState(0);
  const errorHeadingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const query = choice ? `?choice=${encodeURIComponent(choice)}` : "";
        const response = await fetch(`/api/articles/${id}/reading${query}`, { cache: "no-store", signal: controller.signal });
        if (response.status === 404) { if (!controller.signal.aborted) setResult("not_found"); return; }
        if (!response.ok) throw new Error("Reading unavailable");
        const document = parseReading(await response.json());
        if (document.id !== id) throw new Error("Unexpected publication");
        if (!controller.signal.aborted) setResult(document);
      } catch { if (!controller.signal.aborted) setResult("error"); }
    }
    void load();
    return () => controller.abort();
  }, [id, choice, attempt]);

  useEffect(() => {
    if (typeof result === "string" && restoreFocusRef.current) {
      errorHeadingRef.current?.focus({ preventScroll: true });
      restoreFocusRef.current = null;
    }
  }, [result, restoreFocusRef]);
  if (result === "error" || result === "not_found") return <>
    <ReadingBack id={id} />
    <h1 ref={errorHeadingRef} tabIndex={-1}>{result === "not_found" ? m.readingNotFound : m.articleLoadFailure}</h1>
    <p>{result === "not_found" ? m.readingNotFoundDetail : m.articleLoadFailureDetail}</p>
    {result === "error" ? <button className="feed-button" onClick={() => { setResult(null); setAttempt((value) => value + 1); }}>{m.retry}</button> : null}
  </>;
  if (!result) return <><ReadingBack id={id} /><div className="reading-loading" role="status"><span className="sr-only">{m.loading}</span><div className="feed-skeleton" aria-hidden="true"><div className="skeleton-row"><span className="skeleton-title" /><span className="skeleton-meta" /><span className="skeleton-tools" /><span className="skeleton-copy" /><span className="skeleton-copy-short" /></div></div></div></>;
  // Rechecking a title translation keeps the body on screen until the new reading arrives.
  return <ReadingView document={result} shareURL={shareURL} restoreFocusRef={restoreFocusRef} choice={choice} choose={choose} onRefresh={() => { if (!result.body) setResult(null); setAttempt((value) => value + 1); }} />;
}

function ReadingBack({ preview = false, id }: { preview?: boolean; id: number }) {
  const { locale, messages: m } = useI18n();
  const { feedNavigation } = useReadingPreferences();
  return <Link className="reading-back" href={preview ? "/feed/preview" : feedNavigation.returnTo(locale, id)}><ArrowLeftIcon aria-hidden="true" />{preview ? m.backToPreview : m.backToFeed}</Link>;
}

export function ReadingView({ document: doc, choice, choose, onRefresh, preview = false, restoreFocusRef, shareURL }: {
  document: ReadingDocument;
  /** The canonical article URL; preview readings have none and offer no sharing. */
  shareURL?: string;
  choice?: ArticleChoice;
  choose: (value?: ArticleChoice) => void;
  onRefresh?: () => void;
  preview?: boolean;
  restoreFocusRef?: RefObject<Locale | null>;
}) {
  const { locale, messages: m } = useI18n();
  const nameOf = (value: string) => languageName(locale, value) ?? m.unknown;
  const related = relatedSelection(doc.content_type, doc.topics);
  const autonyms = { "pt-BR": "Português", en: "English", es: "Español" };
  const switcher = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (restoreFocusRef?.current) {
      if (restoreFocusRef.current === locale) switcher.current?.querySelector<HTMLButtonElement>('[aria-pressed="true"]')?.focus({ preventScroll: true });
      restoreFocusRef.current = null;
    }
  }, [restoreFocusRef, locale]);
  const originalLocale = locales.find((language) => language.split("-")[0] === doc.original_language.toLowerCase().split("-")[0]);
  const shown = choice === "original" ? originalLocale : choice ?? locale;
  // The platform language clears the article's choice; the original
  // language reads the admitted original rather than a translation.
  function select(language: Locale) {
    choose(language === locale ? undefined : language === originalLocale ? "original" : language);
  }
  const translationStates = {
    queued: m.readingQueued,
    pending: m.readingPending,
    failed: m.readingFailed,
    unavailable: m.readingUnavailable,
    translated: m.readingUnavailable,
    original: m.readingUnavailable,
  };
  return <>
    <ReadingBack preview={preview} id={doc.id} />
    {preview ? <p className="feed-notice" role="note"><strong>{m.preview}</strong> {m.previewReadingNotice}</p> : null}
    <article className="reading-article">
      <h1 lang={doc.scope === "research_abstract" ? doc.original_language : doc.content ? doc.display_language : doc.original_title ? doc.original_language : locale}>{plainMath(doc.content?.title ?? (doc.original_title || m.articleReading))}</h1>
      {/* Right under the title, whether or not the summary is translated yet. */}
      {!doc.body && doc.body_pending ? (() => {
        const explainer = doc.body_pending !== "news";
        return <div className="reading-pending" role="status" lang={locale}>
          <ClockIcon aria-hidden="true" />
          <div><strong>{explainer ? m.explainerPending : m.articleBodyPending}</strong><p>{explainer ? m.explainerPendingDetail : m.articleBodyPendingDetail}</p></div>
        </div>;
      })() : null}
      <div className="reading-attribution">
        <span>{doc.source_name}</span>{doc.author ? <span>{doc.author}</span> : null}
        {doc.published_at || !doc.advisory ? <span>{m.published}: {doc.published_at ? <time dateTime={doc.published_at}>{new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(doc.published_at))}</time> : m.missingDate}</span>
          : <span>{m.catalogAdded} <time dateTime={doc.advisory.date_added}>{new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(doc.advisory.date_added))}</time></span>}
        {doc.source_updated_at ? <span>{m.updated} <time dateTime={doc.source_updated_at}>{new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(doc.source_updated_at))}</time></span> : null}
        <span>{m.originalLanguage}: {nameOf(doc.original_language)}</span>
        {doc.peer_reviewed ? <span>{m.peerReviewed}</span> : null}
        {doc.confirmation ? <span>{doc.confirmation === "confirmed" ? m.newsConfirmed : `${doc.confirmation === "official" ? m.newsOfficial : m.newsReportedBy} ${doc.source_name}`}</span> : null}
      </div>
      <AlsoInSources reports={doc.also_in} />
      <div className="reading-tools">
        <div className="reading-language">
          <span id={`reading-language-${doc.id}`}>{m.readingLanguage}</span>
          <div className="language-switch" ref={switcher} role="group" aria-labelledby={`reading-language-${doc.id}`}>
            {locales.map((language) => <button type="button" lang={language} key={language} aria-pressed={shown === language} onClick={() => select(language)}>{autonyms[language]}</button>)}
            {originalLocale ? null : <button type="button" aria-pressed={choice === "original"} onClick={() => choose("original")}>{m.viewOriginal}</button>}
          </div>
        </div>
        <a className="article-source-link" href={doc.original_url} target="_blank" rel="noopener noreferrer">{m.readSource}<ArrowTopRightIcon aria-hidden="true" /><span className="sr-only"> ({m.sourceNewTab})</span></a>
      </div>
      {shareURL && !preview ? <ShareArticle url={shareURL} title={doc.content?.title ?? (doc.original_title || m.articleReading)} /> : null}
      {doc.content || doc.body ? <>
        {doc.body ? <>
          <h2 className="reading-scope">{doc.body.kind === "news" ? m.articleBodyScope : m.explainerScope}</h2>
          {/* The body is written in this language, not translated: only the title is. */}
          {doc.status === "translated" ? <p className="reading-label">{preview ? m.demoTranslation : doc.translation_kind === "machine" ? m.titleMachineTranslation : m.titleHumanTranslation} {nameOf(doc.display_language)}</p>
            : !doc.content ? <p className="reading-label">{m.titleOriginalLanguage}: {nameOf(doc.original_language)}
              {onRefresh && (doc.status === "queued" || doc.status === "pending" || doc.status === "failed") ? <> <button type="button" className="reading-recheck" onClick={onRefresh}>{m.checkReadingAgain}</button></> : null}</p> : null}
          <p className="reading-label">{doc.body.kind === "news" ? m.articleBodyLabel : m.explainerLabel}{" "}{doc.body.sources.map((source, index) => <Fragment key={source.url}>{index ? ", " : null}<a href={source.url} target="_blank" rel="noopener noreferrer">{source.name}<span className="sr-only"> ({m.sourceNewTab})</span></a></Fragment>)}</p>
          <div className="reading-prose" lang={doc.body.language}>{doc.body.paragraphs.map((paragraph, index) => {
            const part = doc.body?.sections?.[index];
            // An explanation's part heading opens its first paragraph.
            const heading = part && part !== doc.body?.sections?.[index - 1] ? partHeadings(m, doc.body!.kind)[part - 1] : null;
            return <Fragment key={index}>{heading ? <h3>{heading}</h3> : null}<p>{paragraph}</p></Fragment>;
          })}</div>
        </> : null}
        {/* An explanation sits above the abstract or record it explains. */}
        {(!doc.body || doc.body.kind !== "news") && doc.content ? <>
          <h2 className="reading-scope">{doc.research || doc.scope === "research_abstract" ? doc.status === "translated" ? m.researchTranslatedAbstract : m.researchAbstract : m.summaryScope}</h2>
          {doc.status === "translated" ? <p className="reading-label">{preview ? m.demoTranslation : doc.translation_kind === "machine" ? m.machineTranslation : m.humanTranslation}: {nameOf(doc.display_language)}</p> : null}
          <div className="reading-prose" lang={doc.display_language}>{(doc.research?.abstract ?? doc.content.summary) ? (doc.research?.abstract ?? doc.content.summary).split(/\n\s*\n/).map((paragraph, index) => <p key={index}>{plainMath(paragraph)}</p>) : <p lang={locale}>{m.emptySummary}</p>}</div>
          {doc.partial_summary ? <p className="article-partial-note" lang={locale}>{m.partialSummary}</p> : null}
        </> : null}
        {doc.research ? <section className="reading-context" aria-label={m.researchMetadata}>
          <h2>arXiv:{doc.research.id}v{doc.research.version}</h2>
          <p>{doc.research.authors.length ? doc.research.authors.join(", ") : doc.research.creator || m.unknown}</p>
          <p>{doc.research.categories.join(" · ")}</p>
          {doc.research.announced_at ? <p>{m.researchAnnounced}: <time dateTime={doc.research.announced_at}>{new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(doc.research.announced_at))}</time></p> : null}
          <p>{m.researchReviewUnknown}</p>
          {doc.research.license_url ? <a href={doc.research.license_url} target="_blank" rel="noopener noreferrer">{m.researchLicense}<span className="sr-only"> ({m.sourceNewTab})</span></a> : null}
        </section> : null}
      </> : <div className="reading-state" role="status">
        <p>{!doc.original_available ? m.originalUnavailable : translationStates[doc.status]}</p>
        {doc.original_available ? <button className="feed-button" onClick={() => choose("original")}>{m.readOriginalHere}</button> : null}
        {onRefresh && (doc.status === "queued" || doc.status === "pending" || doc.status === "failed") ? <button className="reading-recheck" onClick={onRefresh}>{m.checkReadingAgain}</button> : null}
      </div>}
      {doc.advisory ? <AdvisoryDetails advisory={doc.advisory} /> : null}
      <details className="reading-context"><summary>{m.aboutReading}<ChevronDownIcon aria-hidden="true" /></summary><p>{doc.body && doc.body.kind !== "news" ? m.explainerDetail : doc.research || doc.scope === "research_abstract" ? m.researchAbstractDetail : doc.body ? m.articleBodyDetail : m.summaryScopeDetail}</p>{!preview ? <p>{m.readingContext}</p> : null}</details>
    </article>
    {!preview && related ? <RelatedStories id={doc.id} selection={related} /> : null}
  </>;
}

// CISA's catalog record, shown in full: public data from the KEV catalog.
/** Localized headings of an explanation's four parts (ADR 0064). */
function partHeadings(m: Messages, kind: ArticleBody["kind"]): string[] {
  return kind === "advisory"
    ? [m.advisoryPartWhat, m.advisoryPartDetails, m.advisoryPartImpact, m.advisoryPartClosing]
    : [m.paperPartWhat, m.paperPartDetails, m.paperPartImpact, m.paperPartClosing];
}

function AdvisoryDetails({ advisory: a }: { advisory: AdvisoryReading }) {
  const { locale, messages: m } = useI18n();
  const day = (value: string) => <time dateTime={value}>{new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(value))}</time>;
  const references = a.notes.split(/[;\s]+/).filter((part) => URL.canParse(part) && new URL(part).protocol === "https:");
  return <section className="reading-context advisory-details" aria-label={m.advisoryDetails}>
    <h2>{m.advisoryDetails} · {a.cve_id}</h2>
    <dl>
      <dt>{m.advisoryProduct}</dt><dd lang="en">{a.vendor} · {a.product}</dd>
      <dt>{m.advisoryName}</dt><dd lang="en">{a.name}</dd>
      <dt>{m.advisoryDescription}</dt><dd lang="en">{a.description}</dd>
      <dt>{m.catalogAdded}</dt><dd>{day(a.date_added)}</dd>
      <dt>{m.advisoryAction}</dt><dd lang="en">{a.required_action}</dd>
      <dt>{m.advisoryDue}</dt><dd>{day(a.due_date)}</dd>
      {a.forensic_triage ? <><dt>{m.advisoryForensic}</dt><dd lang="en">{a.forensic_triage}</dd></> : null}
      <dt>{m.advisoryRansomware}</dt><dd>{a.ransomware_use.toLowerCase() === "known" ? m.advisoryRansomwareKnown : m.advisoryRansomwareUnknown}</dd>
      {a.cwes.length ? <><dt>{m.advisoryWeaknesses}</dt><dd>{a.cwes.join(", ")}</dd></> : null}
      {references.length ? <><dt>{m.advisoryNotes}</dt><dd><ul>{references.map((url) => <li key={url}><a href={url} target="_blank" rel="noopener noreferrer">{url.replace(/^https:\/\//, "")}</a></li>)}</ul></dd></> : null}
    </dl>
    <p>{m.advisoryEnglish} <a href={a.nvd_url} target="_blank" rel="noopener noreferrer">{m.advisoryNVD}<span className="sr-only"> ({m.sourceNewTab})</span></a></p>
  </section>;
}
