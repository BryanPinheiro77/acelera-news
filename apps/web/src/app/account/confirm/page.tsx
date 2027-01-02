import { getI18n } from "@/lib/i18n/server";
import { ConfirmForm } from "../forms";

export const dynamic = "force-dynamic";

/** Opened from the verification email; the code arrives in the fragment. */
export default async function ConfirmPage() {
  const { messages } = await getI18n();
  return <>
    <h1>{messages.accountConfirmTitle}</h1>
    <ConfirmForm />
  </>;
}
