import { expect, test } from "./fixtures";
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
    // The landing marks itself ready once its client code has hydrated; one
    // click after that must navigate.
    await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
    const footer = page.locator(".site-footer");
    await footer.getByRole("link", { name: privacy, exact: true }).click();
    await expect(page).toHaveURL(/\/privacy$/);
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
    await expect(page.locator("main time")).toHaveAttribute("datetime", "2026-12-24");
    await expect(footer.locator('nav a[href="/feed"]')).toBeVisible();
    await expect(footer.locator('nav a[href="/papers"]')).toBeVisible();
  });
}

for (const [locale, link, title, corrections] of [
  ["pt-BR", "Sobre o projeto", "Sobre o Acelera News", "Correções"],
  ["en", "About the project", "About Acelera News", "Corrections"],
  ["es", "Sobre el proyecto", "Sobre Acelera News", "Correcciones"],
] as const) {
  test(`the feed footer opens the about page with corrections in ${locale}`, async ({ context, page, baseURL }) => {
    await context.addCookies([{ name: languageCookie, value: locale, url: baseURL! }]);
    await page.goto("/feed");
    await page.locator(".site-footer").getByRole("link", { name: link, exact: true }).click();
    await expect(page).toHaveURL(/\/about$/);
    await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
    const section = page.locator("section", { has: page.getByRole("heading", { name: corrections }) });
    await expect(section).toContainText("bryan.pinheiro77@hotmail.com");
    await expect(page).toHaveTitle(`${title}: Acelera News`);
    for (const width of [320, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    }
  });
}
