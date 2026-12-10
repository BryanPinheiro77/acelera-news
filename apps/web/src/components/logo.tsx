import marks from "@/lib/brand-marks.json";

export function Logo({ pixel = false }: { pixel?: boolean }) {
  return (
    <span className={pixel ? "logo logo-pixel" : "logo"}>
      <svg viewBox="0 0 40 40" fill="none" aria-hidden="true">
        <path d={marks["electric-n"]} fill="currentColor" />
      </svg>
      <span>acelera<span className="wordmark-news">news</span></span>
    </span>
  );
}
