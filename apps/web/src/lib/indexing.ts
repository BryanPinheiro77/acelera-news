// Search engines may index the site only on its agreed HTTPS domain (issue
// #20). While the beta is served by IP or plain HTTP, robots.txt disallows all.
export function indexable(siteURL: string | undefined): boolean {
  if (!siteURL) return false;
  try {
    const url = new URL(siteURL);
    const host = url.hostname;
    const ip = /^\d{1,3}(?:\.\d{1,3}){3}$/.test(host) || host.startsWith("[");
    return url.protocol === "https:" && !ip && host !== "localhost" && host.includes(".");
  } catch {
    return false;
  }
}
