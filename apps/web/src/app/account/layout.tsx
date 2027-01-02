import type { ReactNode } from "react";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { accountOrigin } from "@/lib/account-origin";
import { EmailLinkBridge } from "./email-link-bridge";
import styles from "./account.module.css";

export const metadata = { robots: { index: false, follow: false } };

export default function AccountLayout({ children }: { children: ReactNode }) {
  if (!accountOrigin()) notFound();
  return <div className="site-shell">
    <EmailLinkBridge />
    <SiteHeader active="feed" />
    <main className={styles.main} id="main-content">{children}</main>
    <SiteFooter surface="feed" />
  </div>;
}
