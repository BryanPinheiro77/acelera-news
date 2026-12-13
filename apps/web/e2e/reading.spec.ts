import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const fictionalTitle = /^Synthetic publication \d+ —/;

test("paginates the public feed without exposing the withheld candidate", async ({ page }) => {
  await page.goto("/feed");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(20);
  await page.getByRole("button", { name: "Carregar mais publicações" }).click();
  await expect(titles).toHaveCount(28);
  const links = await titles.evaluateAll((items) => items.map((item) => item.getAttribute("href")));
  expect(new Set(links).size).toBe(28);
  await expect(page.getByRole("link", { name: /^Synthetic publication 43 —/ })).toHaveCount(0);
});

test("opens a filtered paper and reads its admitted original summary", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark", reducedMotion: "reduce" });
  await page.goto("/topics/security?area=papers");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(7);
  await expect(titles.first()).toContainText("Synthetic publication 38");
  const title = await titles.first().innerText();
  await titles.first().click();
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
