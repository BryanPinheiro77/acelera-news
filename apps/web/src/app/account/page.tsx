import { cookies } from "next/headers";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { accountAPI, sessionCookie } from "@/lib/account-api";
import { accountOrigin } from "@/lib/account-origin";
import { getI18n } from "@/lib/i18n/server";
import { AccountForms } from "./forms";
import styles from "./account.module.css";

export const dynamic = "force-dynamic";
export const metadata = { robots: { index: false, follow: false } };

export default async function AccountPage() {
  if (!accountOrigin()) notFound();
  const { messages } = await getI18n();
  const token = (await cookies()).get(sessionCookie)?.value;
  const session = token ? await accountAPI("session", "GET", undefined, token) : null;
  const payload: { email?: unknown; newsletterErasure?: unknown } | null = session?.ok ? await session.json().catch(() => null) : null;
  const email = typeof payload?.email === "string" ? payload.email : null;
  const newsletterErasure = Boolean(email) && payload?.newsletterErasure === "available";
  const unavailable = Boolean(token && !email && session?.status !== 401);
  const canUseEmailFlows = !token || session?.status === 401
    ? (await accountAPI("register", "GET"))?.status === 204
    : false;
  return <div className="site-shell">
    <SiteHeader active="feed" />
    <main className={styles.main} id="main-content">
      <h1>{messages.account}</h1>
      {unavailable && <p role="alert">{messages.accountUnavailable}</p>}
      <AccountForms email={email} canUseEmailFlows={canUseEmailFlows} canLogOut={Boolean(email || unavailable)} newsletterErasure={newsletterErasure} />
    </main>
    <SiteFooter surface="feed" />
  </div>;
}
