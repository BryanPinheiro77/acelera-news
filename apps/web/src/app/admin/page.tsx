import type { Metadata } from "next";
import { cookies } from "next/headers";
import { adminCookie, adminRequest, boundedJSON, isOverview } from "@/lib/admin";
import { Dashboard } from "./dashboard";
import { LoginForm } from "./login-form";
import styles from "./admin.module.css";

export const metadata: Metadata = { title: "Admin: Acelera News", robots: { index: false, follow: false } };

export default async function AdminPage() {
  const token = (await cookies()).get(adminCookie)?.value;
  if (!token) return <main id="main-content" className={styles.page}><LoginForm expired={false} /></main>;
  const response = await adminRequest("overview", { token });
  if (response?.status === 401) return <main id="main-content" className={styles.page}><LoginForm expired /></main>;
  if (response?.status === 404) {
    await response.body?.cancel();
    return <main id="main-content" className={styles.page}><p className={styles.note}>O painel de admin não está configurado neste servidor.</p></main>;
  }
  const overview = response?.ok ? await boundedJSON(response).catch(() => null) : null;
  if (!isOverview(overview)) {
    await response?.body?.cancel().catch(() => {});
    return <main id="main-content" className={styles.page}><p className={styles.error} role="alert">Não foi possível carregar o painel. Recarregue a página em instantes.</p></main>;
  }
  return <main id="main-content" className={styles.page}><Dashboard data={overview} /></main>;
}
