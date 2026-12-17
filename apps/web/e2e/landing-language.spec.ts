import { expect, test } from "@playwright/test";

test("switching the platform language updates printed stories and their bending copies together", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  const root = page.locator(".landing-walkthrough");
  await expect(root).toHaveAttribute("data-paper-book", "");
  await root.evaluate((node) => { node.setAttribute("data-test-mounted", "yes"); });
  await root.locator(".paper-book").scrollIntoViewIfNeeded();
  await expect(root.locator(".paper-leaf").first().locator(".paper-curl")).toHaveCount(1);
  for (const [locale, label, step] of [["en", "English", "Step 1 of 3"], ["es", "Español", "Paso 1 de 3"], ["pt-BR", "Português", "Passo 1 de 3"]]) {
    await page.locator(".account-menu > summary").click();
    await page.getByRole("button", { name: label, exact: true }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", locale);
    await expect(root).toHaveAttribute("data-test-mounted", "yes");
    await root.locator(".paper-book").scrollIntoViewIfNeeded();
    const leaf = root.locator(".paper-leaf").first();
    const original = leaf.locator(":scope > .paper-left");
    await expect(original.locator(".paper-issue")).toContainText(step);
    await expect.poll(async () => {
      const expected = await original.textContent();
      return leaf.locator(".paper-curl .paper-left").evaluateAll((copies, text) =>
        copies.length === 10 && copies.every((copy) => copy.textContent === text), expected);
    }).toBe(true);
    expect(await root.locator(".paper-leaf").evaluateAll((leaves) =>
      leaves.every((leaf) => leaf.querySelectorAll(":scope > .paper-curl").length <= 1))).toBe(true);
  }
});
