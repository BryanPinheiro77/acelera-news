import { redirect } from "next/navigation";
import { getI18n } from "@/lib/i18n/server";
import { AccountSettings } from "./forms";
import { accountState } from "./state";

export const dynamic = "force-dynamic";

export default async function AccountPage() {
  const { email, unavailable, newsletterErasure } = await accountState();
  if (!email && !unavailable) redirect("/account/sign-in");
  const { messages } = await getI18n();
  return <>
    <h1>{messages.account}</h1>
    {unavailable && <p role="alert">{messages.accountUnavailable}</p>}
    <AccountSettings email={email} newsletterErasure={newsletterErasure} />
  </>;
}
