import assert from "node:assert/strict";
import { test } from "node:test";
import { emailCode, emailLinkRedirect } from "../src/lib/account-link.ts";

const code = "Ab-_".repeat(10) + "xyz";

test("email links before #241 reach the page that asks for the password", () => {
  // /account redirects signed-out readers to sign-in and the browser keeps the fragment.
  for (const path of ["/account", "/account/sign-in", "/account/register"]) {
    assert.equal(emailLinkRedirect(path, `#verify=${code}`), `/account/confirm#verify=${code}`);
    assert.equal(emailLinkRedirect(path, `#reset=${code}`), `/account/reset-password#reset=${code}`);
  }
});

test("current email links stay where they are and a wrong page is corrected", () => {
  assert.equal(emailLinkRedirect("/account/confirm", `#verify=${code}`), null);
  assert.equal(emailLinkRedirect("/account/reset-password", `#reset=${code}`), null);
  assert.equal(emailLinkRedirect("/account/confirm", `#reset=${code}`), `/account/reset-password#reset=${code}`);
});

test("anything that is not a whole code is ignored", () => {
  for (const hash of ["", "#verify=", `#verify=${code}x`, `#verify=${code.slice(1)}`, `#other=${code}`, `#verify=${code.slice(0, 42)}!`]) {
    assert.equal(emailCode(hash), null, hash);
    assert.equal(emailLinkRedirect("/account/sign-in", hash), null, hash);
  }
  assert.deepEqual(emailCode(`#reset=${code}`), { kind: "reset", code });
});
