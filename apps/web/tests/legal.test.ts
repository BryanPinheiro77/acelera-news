import assert from "node:assert/strict";
import test from "node:test";
import { accountPrivacyState, privacy, privacyPolicy } from "../src/lib/legal.ts";
import { locales } from "../src/lib/i18n/locales.ts";

test("the account state follows the origin, then the retained-data flag", () => {
  assert.equal(accountPrivacyState(null, undefined), "none");
  assert.equal(accountPrivacyState("https://aceleranews.com.br", undefined), "open");
  assert.equal(accountPrivacyState("https://aceleranews.com.br", "1"), "open");
  // Closing the page keeps the disclosure while accounts are still stored.
  assert.equal(accountPrivacyState(null, "1"), "closed");
  assert.equal(accountPrivacyState(null, "true"), "none");
});

test("the privacy policy describes accounts while they are open or still stored", () => {
  for (const locale of locales) {
    assert.deepEqual(privacyPolicy(locale, "none"), privacy[locale]);
    for (const state of ["open", "closed"] as const) {
      const policy = privacyPolicy(locale, state);
      const headings = policy.sections.map((section) => section.heading);
      assert.equal(policy.sections.length, privacy[locale].sections.length + 1, `${locale} ${state}`);
      assert.ok(!headings.includes(privacy[locale].sections[0].heading), `${locale} ${state} keeps the no-account statement`);
      assert.equal(headings[1], privacy[locale].sections[1].heading, `${locale} ${state} moved the newsletter section`);
      const account = policy.sections[2].body.join(" ");
      for (const fact of ["__Host-acelera-session", "Argon2id", "Have I Been Pwned", "Resend", "SHA-1"]) {
        assert.ok(account.includes(fact), `${locale} ${state} account section lacks ${fact}`);
      }
      assert.deepEqual(policy.sections.slice(3), privacy[locale].sections.slice(2), `${locale} ${state}`);
    }
    const open = privacyPolicy(locale, "open").sections[2].body;
    const closed = privacyPolicy(locale, "closed").sections[2].body;
    assert.deepEqual(closed.slice(1), open, `${locale} closed adds only the closed note`);
    assert.ok(closed[0].includes("@"), `${locale} closed note gives the contact for deletion`);
  }
});
