"use client";

import { useActionState } from "react";
import type { AdminResult } from "@/lib/admin";
import { loginAdmin } from "./actions";
import styles from "./admin.module.css";

const messages: Record<Exclude<AdminResult, null>, string> = {
  invalid: "Senha incorreta.",
  limited: "Muitas tentativas. Aguarde 15 minutos e tente de novo.",
  unavailable: "O painel não respondeu. Tente de novo em instantes.",
};

export function LoginForm({ expired }: { expired: boolean }) {
  const [result, action, pending] = useActionState(loginAdmin, null);
  return <form className={styles.login} action={action}>
    <h1>Admin</h1>
    {expired && !result ? <p className={styles.note}>Sua sessão terminou. Entre de novo.</p> : null}
    <label htmlFor="admin-password">Senha</label>
    <input id="admin-password" name="password" type="password" autoComplete="current-password" required maxLength={1024} autoFocus />
    <button type="submit" disabled={pending}>{pending ? "Entrando…" : "Entrar"}</button>
    <p className={styles.error} role="alert">{result ? messages[result] : ""}</p>
  </form>;
}
