import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test("disabled newsletter explains availability and cannot collect addresses", async ({ page }) => {
  await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: false } }));
  await page.goto("/newsletter");
  await expect(page.getByRole("heading", { name: "A semana tech, no seu e-mail." })).toBeVisible();
  await expect(page.getByLabel("Seu e-mail")).toBeDisabled();
  await expect(page.getByRole("status")).toContainText("Ainda não estamos guardando endereços");
});

test("synthetic subscription requires explicit consent and explains confirmation", async ({ page }) => {
  await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: true } }));
  let calls = 0;
  await page.route("**/api/newsletter/subscribe", route => {
    calls++;
    expect(route.request().postDataJSON()).toEqual({ email: "synthetic@fixture.invalid", consent: true });
    return route.fulfill({ status: 202, json: { status: "accepted" } });
  });
  await page.goto("/newsletter");
  await page.getByLabel("Seu e-mail").fill("synthetic@fixture.invalid");
  await page.getByRole("button", { name: "Receber por e-mail" }).click();
  expect(calls).toBe(0);
  await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Receber por e-mail" }).click();
  await expect(page.getByRole("status")).toContainText("Confira seu e-mail.");
  await expect(page.getByRole("status")).toContainText("Se a solicitação puder ser concluída");
  await expect(page.getByRole("status")).toContainText("clique em Confirmar inscrição");
  expect(calls).toBe(1);
});

test("landing offers the newsletter signup and explains the confirmation email", async ({ page }) => {
  await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: true } }));
  await page.route("**/api/newsletter/subscribe", route => route.fulfill({ status: 202, json: { status: "accepted" } }));
  await page.goto("/");
  const section = page.locator("#newsletter");
  await expect(section.getByRole("heading", { name: "A semana tech, no seu e-mail." })).toBeVisible();
  // The example address uses the muted text token, not the browser's gray.
  const input = section.getByLabel("Seu e-mail");
  await expect(input).toBeEnabled();
  const [placeholder, muted] = await input.evaluate((node) => [getComputedStyle(node, "::placeholder").color,
    getComputedStyle(document.querySelector(".newsletter-privacy")!).color]);
  expect(placeholder).toBe(muted);
  await section.getByLabel("Seu e-mail").fill("synthetic@fixture.invalid");
  await section.getByRole("checkbox").check();
  await section.getByRole("button", { name: "Receber por e-mail" }).click();
  await expect(section.getByRole("status")).toContainText("Confira seu e-mail.");
  await expect(section.getByRole("button", { name: "Receber por e-mail" })).toBeDisabled();
});

for (const action of ["confirm", "unsubscribe"] as const) {
  test(`${action} ignores an older response after a new link replaces the credential`, async ({ page }) => {
    const tokenA = "A".repeat(43);
    const tokenB = "B".repeat(42) + "A";
    // Model an already dispatched operation whose result still arrives despite
    // client cancellation. Correctness must not depend on abort undoing it.
    await page.addInitScript(({ action, tokenA }) => {
      const original = window.fetch.bind(window);
      window.fetch = (input, init) => {
        if (String(input).endsWith(`/api/newsletter/${action}`) && typeof init?.body === "string" && JSON.parse(init.body).token === tokenA) {
          return original(input, { ...init, signal: undefined });
        }
        return original(input, init);
      };
    }, { action, tokenA });
    await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: true } }));
    let release!: () => void;
    const pending = new Promise<void>(resolve => { release = resolve; });
    const calls: string[] = [];
    await page.route(`**/api/newsletter/${action}`, async route => {
      const token: string = route.request().postDataJSON().token;
      calls.push(token);
      if (token === tokenA) await pending;
      await route.fulfill({ status: 202, json: { status: "accepted" } });
    });
    await page.goto(`/newsletter/${action}#token=${tokenA}`);
    const button = page.getByRole("button", { name: action === "confirm" ? "Confirmar inscrição" : "Cancelar inscrição" });
    await button.click();
    await expect.poll(() => calls.length).toBe(1);
    await page.evaluate(token => { window.location.hash = `token=${token}`; }, tokenB);
    await expect(button).toBeEnabled();
    const oldResponse = page.waitForResponse(response => response.url().endsWith(`/api/newsletter/${action}`));
    release();
    await (await oldResponse).finished();
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    await expect(button).toBeEnabled();
    await expect(page.getByRole("status")).not.toContainText(action === "confirm" ? "Inscrição confirmada" : "cancelamento concluído");
    await button.click();
    await expect.poll(() => calls).toEqual([tokenA, tokenB]);
    await expect(page.getByRole("status")).toContainText(action === "confirm" ? "Inscrição confirmada" : "cancelamento concluído");
  });

  test(`${action} never consumes a link on GET and uses a private POST`, async ({ page }) => {
    const token = "A".repeat(43);
    let calls = 0;
    await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: action === "confirm" } }));
    await page.route(`**/api/newsletter/${action}`, route => {
      calls++;
      expect(route.request().method()).toBe("POST");
      expect(route.request().postDataJSON()).toEqual({ token });
      expect(route.request().url()).not.toContain(token);
      return route.fulfill({ status: 202, json: { status: "accepted" } });
    });
    await page.goto(`/newsletter/${action}#token=${token}`);
    const button = page.getByRole("button", { name: action === "confirm" ? "Confirmar inscrição" : "Cancelar inscrição" });
    await expect(button).toBeEnabled();
    expect(calls).toBe(0);
    expect(page.url()).not.toContain(token);
    await expect(page.locator("body")).not.toContainText(token);
    await button.click();
    await expect(page.getByRole("status")).toContainText(action === "confirm" ? "Inscrição confirmada" : "cancelamento concluído");
    expect(calls).toBe(1);
    await expect(button).toBeDisabled();
  });
}

test("invalid and failed links stay recoverable without inventing success", async ({ page }) => {
  await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: true } }));
  await page.goto("/newsletter/confirm#token=invalid");
  await expect(page.getByRole("status")).toContainText("inválido ou expirou");
  await expect(page.getByRole("button", { name: "Confirmar inscrição" })).toBeDisabled();
  await page.route("**/api/newsletter/confirm", route => route.fulfill({ status: 503, json: { error: "unavailable" } }));
  await page.goto(`/newsletter/confirm#token=${"A".repeat(43)}`);
  await page.getByRole("button", { name: "Confirmar inscrição" }).click();
  await expect(page.getByRole("status")).toContainText("Tente novamente");
});

test("newsletter preserves readable layout, focus and contrast across themes and widths", async ({ page }) => {
  await page.route("**/api/newsletter/status", route => route.fulfill({ json: { enabled: true } }));
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/newsletter");
    await expect(page.getByLabel("Seu e-mail")).toBeEnabled();
    for (const theme of ["light", "dark"]) {
      await page.evaluate(value => { document.documentElement.dataset.theme = value; }, theme);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      await page.getByLabel("Seu e-mail").focus();
      await expect(page.getByLabel("Seu e-mail")).toBeFocused();
      const result = await new AxeBuilder({ page }).include("main").analyze();
      expect(result.violations).toEqual([]);
    }
  }
});
