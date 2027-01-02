"use client";

import { useEffect } from "react";
import { emailLinkRedirect } from "@/lib/account-link";

/** Sends an email link that landed on the wrong account page to the right one. */
export function EmailLinkBridge() {
  useEffect(() => {
    const target = emailLinkRedirect(window.location.pathname, window.location.hash);
    if (target) window.location.replace(target);
  }, []);
  return null;
}
