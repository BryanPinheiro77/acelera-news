import { redirect } from "next/navigation";
import { getI18n } from "@/lib/i18n/server";
import { ForgotPasswordForm } from "../forms";
import { accountState, emailFlowsAvailable } from "../state";

export const dynamic = "force-dynamic";

export default async function ForgotPasswordPage() {
  if ((await accountState()).email) redirect("/account");
  const [{ messages }, emailFlows] = await Promise.all([getI18n(), emailFlowsAvailable()]);
  return <>
    <h1>{messages.accountForgotPassword}</h1>
    <ForgotPasswordForm emailFlows={emailFlows} />
  </>;
}
