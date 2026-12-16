import { expect, test } from "@playwright/test";

test("landing advertises a fetchable newspaper sharing image and descriptive alt text", async ({ page, request }) => {
  await page.goto("/");
  const image = page.locator('meta[property="og:image"]');
  await expect(image).toHaveAttribute("content", /\/opengraph-image\.png\?/);
  await expect(page.locator('meta[property="og:image:alt"]')).toHaveAttribute("content", /Acelera News.*AceleraDev/);
  await expect(page.locator('meta[property="og:image:width"]')).toHaveAttribute("content", "1200");
  await expect(page.locator('meta[property="og:image:height"]')).toHaveAttribute("content", "630");
  const response = await request.get((await image.getAttribute("content"))!);
  expect(response.ok()).toBe(true);
  expect(response.headers()["content-type"]).toContain("image/png");
  const png = await response.body();
  expect(png.subarray(0, 8).toString("hex")).toBe("89504e470d0a1a0a");
  expect(png.readUInt32BE(16)).toBe(1200);
  expect(png.readUInt32BE(20)).toBe(630);
});
