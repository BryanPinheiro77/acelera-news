// Safe automatic reload after a release (ADR 0046). A visible tab is never
// reloaded: the check runs only after the tab has been hidden for a while, and
// only when nothing on the page would be lost.

export const HIDDEN_BEFORE_CHECK_MS = 5 * 60_000;
export const RECHECK_WHILE_HIDDEN_MS = 15 * 60_000;
const RESTORE_KEY = "acelera-release-restore";
const RESTORE_MAX_AGE_MS = 60 * 60_000;

let unsafe = false;

// The feed calls this after appending older pages: a reload would drop them.
export function markUnsafeToReload(): void {
  unsafe = true;
}

export function resetReloadSafety(): void {
  unsafe = false;
}

type Focus = { tagName: string; value?: string } | null;

// Unsaved typing in a field also blocks a reload.
export function safeToReload(focused: Focus): boolean {
  if (unsafe) return false;
  if (!focused) return true;
  const tag = focused.tagName.toUpperCase();
  return !((tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") && (focused.value ?? "") !== "");
}

export function isNewRelease(built: string, served: unknown): boolean {
  return built !== "" && typeof served === "string" && /^[0-9a-f]{40}$/.test(served) && served !== built;
}

type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;

export function saveRestore(store: Store, url: string, y: number, now: number): void {
  try { store.setItem(RESTORE_KEY, JSON.stringify({ url, y: Math.max(0, Math.round(y)), at: now })); } catch {}
}

// Returns the scroll position to restore for this URL, once.
export function takeRestore(store: Store, url: string, now: number): number | null {
  try {
    const raw = store.getItem(RESTORE_KEY);
    if (!raw) return null;
    store.removeItem(RESTORE_KEY);
    const saved = JSON.parse(raw) as { url?: unknown; y?: unknown; at?: unknown };
    if (saved.url !== url || typeof saved.y !== "number" || typeof saved.at !== "number" || now - saved.at > RESTORE_MAX_AGE_MS || now < saved.at) return null;
    return saved.y;
  } catch {
    return null;
  }
}
