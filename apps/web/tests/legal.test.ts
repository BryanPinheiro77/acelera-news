import assert from "node:assert/strict";
import test from "node:test";
import { privacy, privacyPolicy } from "../src/lib/legal.ts";
import { locales } from "../src/lib/i18n/locales.ts";

test("the privacy policy mentions accounts only while they are enabled", () => {
  for (const locale of locales) {
    assert.deepEqual(privacyPolicy(locale, false), privacy[locale]);
    const withAccounts = privacyPolicy(locale, true);
    const headings = withAccounts.sections.map((section) => section.heading);
    assert.equal(withAccounts.sections.length, privacy[locale].sections.length + 1, locale);
    assert.ok(!headings.includes(privacy[locale].sections[0].heading), `${locale} keeps the no-account statement`);
    assert.equal(headings[1], privacy[locale].sections[1].heading, `${locale} moved the newsletter section`);
    const account = withAccounts.sections[2].body.join(" ");
    for (const fact of ["__Host-acelera-session", "Argon2id", "Have I Been Pwned", "Resend", "SHA-1"]) {
      assert.ok(account.includes(fact), `${locale} account section lacks ${fact}`);
    }
    assert.deepEqual(withAccounts.sections.slice(3), privacy[locale].sections.slice(2), locale);
  }
});
