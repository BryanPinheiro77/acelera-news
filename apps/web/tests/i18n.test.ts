import assert from "node:assert/strict";
import { test } from "node:test";
import { locales, isLocale, resolveLocale } from "../src/lib/i18n/locales.ts";
import { messagesFor } from "../src/lib/i18n/messages.ts";

test("only explicit supported locale preferences override the Portuguese default", () => {
  for (const locale of locales) { assert.equal(isLocale(locale), true); assert.equal(resolveLocale(locale), locale); }
  for (const invalid of [undefined, null, "", "fr", "EN", "es,en;q=0.9", "__proto__", { locale: "en" }]) {
    assert.equal(isLocale(invalid), false);
    assert.equal(resolveLocale(invalid), "pt-BR");
  }
});

test("every shipped message is available and nonempty in all three interface locales", () => {
  const reference = Object.keys(messagesFor("pt-BR")).sort();
  for (const locale of locales) {
    const messages = messagesFor(locale);
    assert.deepEqual(Object.keys(messages).sort(), reference);
    for (const [key, value] of Object.entries(messages)) assert.ok(typeof value === "string" && value.trim(), `${locale}.${key}`);
  }
  assert.equal(messagesFor("en").publications, "Publications");
  assert.equal(messagesFor("es").publications, "Publicaciones");
});

test("all locales distinguish unavailable translation and failed reading from empty success", () => {
  for (const locale of locales) {
    const messages = messagesFor(locale);
    assert.notEqual(messages.loadFailure, messages.emptyTitle);
    assert.notEqual(messages.refreshFailure, messages.updates);
    assert.ok(messages.readingUnavailable.trim());
    assert.notEqual(messages.readingUnavailable, messages.loading);
    assert.notEqual(messages.previewCountOne, messages.previewCount);
  }
});

test("language names are fixed strings, the same on the server and in every browser (#178)", async () => {
  const { languageName } = await import("../src/lib/i18n/language-names.ts");
  assert.equal(languageName("pt-BR", "en"), "inglês");
  assert.equal(languageName("pt-BR", "pt-BR"), "português (Brasil)");
  assert.equal(languageName("en", "pt-BR"), "Portuguese (Brazil)");
  assert.equal(languageName("es", "es"), "español");
  assert.equal(languageName("en", "und"), undefined);
  // Variants take their base language's fixed name.
  assert.equal(languageName("pt-BR", "en-US"), "inglês");
  assert.equal(languageName("en", "pt-PT"), "Portuguese");
  assert.equal(languageName("es", "es-AR"), "español");
  // Other languages keep a name, in the locale's capitalization.
  assert.equal(languageName("pt-BR", "fr"), "francês");
  assert.equal(languageName("en", "fr"), "French");
  // Inherited properties and invalid codes are not languages.
  for (const code of ["constructor", "toString", "__proto__", "", "not a code"]) assert.equal(languageName("pt-BR", code), undefined, code);
});
