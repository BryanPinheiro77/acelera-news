import { expect, test } from "@playwright/test";

// The e2e API runs without ADMIN_PASSWORD_HASH, so the panel is disabled in Go
// (ADR 0060): the page must stay unindexed and never show data.
test("admin page asks for the password, stays unindexed and shows nothing while disabled", async ({ context, page }) => {
  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "Admin" })).toBeVisible();
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  await page.getByLabel("Senha").fill("synthetic admin passphrase");
  await page.getByRole("button", { name: "Entrar" }).click();
  await expect(page.locator("main").getByRole("alert")).toHaveText("O painel não respondeu. Tente de novo em instantes.");
  expect((await context.cookies()).some((cookie) => cookie.name.includes("acelera-admin"))).toBe(false);

  // Browsers refuse a __Host- cookie over plain HTTP, so send it as a header.
  await page.setExtraHTTPHeaders({ cookie: `__Host-acelera-admin=${"A".repeat(43)}` });
  await page.goto("/admin");
  await expect(page.getByText("O painel de admin não está configurado neste servidor.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Newsletter" })).toHaveCount(0);
});
