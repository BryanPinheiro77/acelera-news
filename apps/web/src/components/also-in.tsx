"use client";

import { Fragment } from "react";
import type { AlsoIn } from "@/lib/reading-contract";
import { useI18n } from "./i18n-provider";

/** Other sources' reports of the same story (ADR 0067), linked to their originals. */
export function AlsoInSources({ reports }: { reports?: AlsoIn[] }) {
  const { messages: m } = useI18n();
  if (!reports?.length) return null;
  return <p className="article-also-in">{m.alsoIn}:{" "}{reports.map((report, index) => <Fragment key={report.id}>
    {index ? ", " : null}<a href={report.url} target="_blank" rel="noopener noreferrer">{report.source_name}<span className="sr-only"> ({m.sourceNewTab})</span></a>
  </Fragment>)}</p>;
}
