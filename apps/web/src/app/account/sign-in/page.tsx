import { redirect } from "next/navigation";
import { getI18n } from "@/lib/i18n/server";
import { SignInForm } from "../forms";
import { accountState, emailFlowsAvailable } from "../state";

export const dynamic = "force-dynamic";

export default async function SignInPage({ searchParams }: { searchParams: Promise<{ [key: string]: string | string[] | undefined }> }) {
  if ((await accountState()).email) redirect("/account");
  const [{ messages }, { from }, emailFlows] = await Promise.all([getI18n(), searchParams, emailFlowsAvailable()]);
  const notice = from === "verified" ? messages.accountVerified : from === "reset" ? messages.accountPasswordReset : null;
  return <>
    <h1>{messages.signIn}</h1>
    {notice && <p role="status">{notice}</p>}
    <SignInForm emailFlows={emailFlows} />
  </>;
}
