import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { languageCookie } from "../src/lib/i18n/locales";

const fictionalTitle = /^Synthetic publication \d+ —/;

test("paginates the public feed without exposing the withheld candidate", async ({ page }) => {
  await page.goto("/feed");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(20);
  await expect(page.getByText("Tradução indisponível", { exact: true })).toHaveCount(20);
  await page.getByRole("button", { name: "Carregar mais publicações" }).click();
  await expect(titles).toHaveCount(28);
  const links = await titles.evaluateAll((items) => items.map((item) => item.getAttribute("href")));
  expect(new Set(links).size).toBe(28);
  await expect(page.getByRole("link", { name: /^Synthetic publication 43 —/ })).toHaveCount(0);
});

test("shows a stored translation with its language and keeps the original source link", async ({ context, page, baseURL }) => {
  await context.addCookies([{ name: languageCookie, value: "es", url: baseURL! }]);
  await page.route("**/api/articles?area=news", async (route) => {
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    const document = await response.json();
    expect(document.reading_language).toBe("es");
    const [first, waiting, ...others] = document.items;
    await route.fulfill({ response, json: {
      ...document,
      items: [{ ...first, reading: {
        status: "translated", display_language: "es", translation_kind: "machine",
        content: { title: "Título sintético para la prueba", summary: "Traducción ficticia para la prueba." },
      } }, { ...waiting, reading: { status: "queued", display_language: "en" } }, ...others],
    } });
  });
  await page.goto("/feed");
  const card = page.locator(".article-row").first();
  await expect(card.getByRole("heading", { name: "Título sintético para la prueba" })).toHaveAttribute("lang", "es");
  await expect(card.getByText("Traducción ficticia para la prueba.")).toHaveAttribute("lang", "es");
  await expect(card.getByText("Traducción por IA")).toBeVisible();
  await expect(card.getByRole("link", { name: /fuente/i })).toHaveAttribute(
    "href", "https://www.infoq.com/news/synthetic-ui-fixture-42/",
  );
  const queued = page.locator(".article-row").nth(1);
  await expect(queued.getByText("Traducción en cola", { exact: true })).toBeVisible();
  await expect(queued.getByRole("heading", { name: fictionalTitle })).toHaveAttribute("lang", "en");
  await expect(page.getByText("Traducción no disponible", { exact: true })).toHaveCount(18);
  await page.unroute("**/api/articles?area=news");
  const cardLink = await card.getByRole("heading").getByRole("link").getAttribute("href");
  // This production build is served over loopback HTTP in CI. Exercise the
  // saved preference without relying on WebKit accepting a Secure Set-Cookie.
  await context.addCookies([{ name: languageCookie, value: "en", url: baseURL! }]);
  await page.reload();
  await expect(page.getByRole("heading", { name: "News", exact: true })).toBeVisible();
  await expect(card.getByRole("heading", { name: /^Synthetic publication 42 —/ })).toHaveAttribute("lang", "en");
  expect(await card.getByRole("heading").getByRole("link").getAttribute("href")).toBe(cardLink);
  await expect(page.getByText("Translation unavailable", { exact: true })).toHaveCount(0);
});

test("opens a filtered paper and reads its admitted original summary", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark", reducedMotion: "reduce" });
  await page.goto("/topics/security?area=papers");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(7);
  await expect(titles.first()).toContainText("Synthetic publication 38");
  const title = await titles.first().innerText();
  await page.route(/\/api\/articles\/\d+\/reading$/, async (route) => {
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await route.fulfill({ response, json: {
      ...await response.json(),
      status: "queued",
      reason: "translation_queued",
    } });
  });
  await titles.first().click();
  await expect(page.getByText("A tradução para este idioma está na fila.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Verificar novamente" })).toBeVisible();
  await page.getByRole("button", { name: "Ler original aqui" }).click();
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
  await expect(page.getByText(/Fictional publication for local discovery tests/)).toBeVisible();
  await expect(page.getByRole("link", { name: /Abrir fonte original/ })).toHaveAttribute(
    "href",
    "https://www.infoq.com/news/synthetic-ui-fixture-38/",
  );
  const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze();
  expect(results.violations).toEqual([]);
});
