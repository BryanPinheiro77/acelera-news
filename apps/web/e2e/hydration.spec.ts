import { expect, test } from "@playwright/test";
import { languageName } from "../src/lib/i18n/language-names";
import { languageCookie, locales } from "../src/lib/i18n/locales";
import { messagesFor } from "../src/lib/i18n/messages";

// Language names once came from Intl.DisplayNames, which WebKit capitalizes
// differently from Node and Chromium ("Inglês" vs "inglês"), so the server
// and the browser rendered different text (#178). Every browser must show the
// same fixed names, without hydration errors.
for (const locale of locales) {
  test(`shows fixed language names without hydration errors in ${locale}`, async ({ context, page, baseURL }) => {
    await context.addCookies([{ name: languageCookie, value: locale, url: baseURL! }]);
    const errors: string[] = [];
    page.on("console", (message) => { if (message.type() === "error") errors.push(message.text()); });
    page.on("pageerror", (error) => errors.push(error.message));
    const m = messagesFor(locale);
    await page.goto("/feed");
    await expect(page.getByText(`${m.originalLanguage}: ${languageName(locale, "en")}`, { exact: true }).first()).toBeVisible();
    await page.getByRole("main").getByRole("link", { name: /^Synthetic publication \d+ —/ }).first().click();
    await expect(page.getByText(`${m.originalLanguage}: ${languageName(locale, "en")}`, { exact: true }).first()).toBeVisible();
    expect(errors.filter((text) => /hydrat|did not match/i.test(text))).toEqual([]);
  });
}
