// State-changing admin actions accept only the canonical site origin, or a
// same-origin fetch without Origin (ADR 0023's application check).
export function allowsAdminMutation(request: Pick<Headers, "get">, siteURL = process.env.SITE_URL): boolean {
  if (!siteURL || !URL.canParse(siteURL)) return false;
  const site = new URL(siteURL).origin;
  const origin = request.get("origin");
  return origin === null ? request.get("sec-fetch-site") === "same-origin" : origin === site;
}
