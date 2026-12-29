"use client";

import { Fragment } from "react";
import Link from "next/link";
import type { AlsoIn } from "@/lib/reading-contract";
import { useI18n } from "./i18n-provider";

/**
 * Other sources' reports of the same story (ADR 0067), linked to their
 * internal pages, which keep each original link.
 */
export function AlsoInSources({ reports }: { reports?: AlsoIn[] }) {
  const { messages: m } = useI18n();
  if (!reports?.length) return null;
  return <p className="article-also-in">{m.alsoIn}:{" "}{reports.map((report, index) => <Fragment key={report.id}>
    {index ? ", " : null}<Link href={`/articles/${report.id}`}>{report.source_name}</Link>
  </Fragment>)}</p>;
}
