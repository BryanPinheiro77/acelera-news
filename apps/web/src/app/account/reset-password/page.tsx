import { getI18n } from "@/lib/i18n/server";
import { ResetPasswordForm } from "../forms";

export const dynamic = "force-dynamic";

/** Opened from the password reset email; the code arrives in the fragment. */
export default async function ResetPasswordPage() {
  const { messages } = await getI18n();
  return <>
    <h1>{messages.accountResetPassword}</h1>
    <ResetPasswordForm />
  </>;
}
