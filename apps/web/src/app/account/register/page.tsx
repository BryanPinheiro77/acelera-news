import { redirect } from "next/navigation";
import { getI18n } from "@/lib/i18n/server";
import { RegisterForm } from "../forms";
import { accountState, emailFlowsAvailable } from "../state";

export const dynamic = "force-dynamic";

export default async function RegisterPage() {
  if ((await accountState()).email) redirect("/account");
  const [{ messages }, emailFlows] = await Promise.all([getI18n(), emailFlowsAvailable()]);
  return <>
    <h1>{messages.register}</h1>
    <RegisterForm emailFlows={emailFlows} />
  </>;
}
