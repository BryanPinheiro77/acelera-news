export function canonicalOrigin(value: string | undefined): string | null {
  if (!value) return null;
  try {
    const url = new URL(value);
    if ((url.protocol === "https:" || url.protocol === "http:") && url.origin === value) return value;
    return null;
  } catch {
    return null;
  }
}

export function accountOrigin(): string | null {
  const origin = canonicalOrigin(process.env.ACCOUNT_WEB_ORIGIN);
  if (process.env.NODE_ENV === "production" && !origin?.startsWith("https://")) return null;
  return origin;
}

export function allowsAccountMutation(request: Pick<Headers, "get">, origin: string | null): boolean {
  if (!origin) return false;
  const supplied = request.get("origin");
  return supplied === null ? request.get("sec-fetch-site") === "same-origin" : supplied === origin;
}
