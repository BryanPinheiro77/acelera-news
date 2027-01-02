// Account email links carry the code in the URL fragment, which browsers never
// send to the server: /account/confirm#verify=… or /account/reset-password#reset=….

export type EmailCode = { kind: "verify" | "reset"; code: string };

const emailLinkPages = { verify: "/account/confirm", reset: "/account/reset-password" } as const;

export function emailCode(hash: string): EmailCode | null {
  const match = /^#(verify|reset)=([A-Za-z0-9_-]{43})$/.exec(hash);
  return match ? { kind: match[1] as EmailCode["kind"], code: match[2] } : null;
}

/**
 * The page a reader holding this fragment should be on, or null to stay.
 * Links sent before #241 point at /account#…; the server redirect from
 * /account to sign-in keeps the fragment, so any account page forwards it.
 */
export function emailLinkRedirect(pathname: string, hash: string): string | null {
  const found = emailCode(hash);
  if (!found) return null;
  const page = emailLinkPages[found.kind];
  return pathname === page ? null : page + hash;
}
