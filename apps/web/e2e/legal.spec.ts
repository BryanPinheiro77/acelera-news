import { expect, test } from "@playwright/test";
import { languageCookie } from "../src/lib/i18n/locales";

for (const [locale, privacy, terms] of [
  ["pt-BR", "Política de Privacidade", "Termos de Uso"],
  ["en", "Privacy Policy", "Terms of Use"],
  ["es", "Política de Privacidad", "Términos de Uso"],
] as const) {
  test(`footer opens readable legal pages in ${locale} without an account`, async ({ context, page, baseURL }) => {
    await context.addCookies([{ name: languageCookie, value: locale, url: baseURL! }]);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    // A click that lands while the landing hydrates can be dropped by the
    // client router; wait for the page to settle, then retry until it navigates.
    await page.waitForLoadState("networkidle");
    const footer = page.locator(".site-footer");
    await expect(async () => {
      await footer.getByRole("link", { name: privacy, exact: true }).click();
      await expect(page).toHaveURL(/\/privacy$/, { timeout: 2000 });
    }).toPass();
    await expect(page.getByRole("heading", { name: privacy, exact: true })).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", locale);
    for (const [width, colorScheme] of [[390, "dark"], [1440, "light"]] as const) {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    }
    await footer.getByRole("link", { name: terms, exact: true }).click();
    await expect(page).toHaveURL(/\/terms$/);
    await expect(page.getByRole("heading", { name: terms, exact: true })).toBeVisible();
    await expect(page.locator("main time")).toHaveAttribute("datetime", "2026-12-22");
    await expect(footer.locator('nav a[href="/feed"]')).toBeVisible();
    await expect(footer.locator('nav a[href="/papers"]')).toBeVisible();
  });
}
