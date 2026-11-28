import { expect, test } from "@playwright/test";

test("guest: catalog loads, filters narrow grid, product and vibe work", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle(/Алкогусь/);
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  const cards = page.getByTestId("product-card");
  const before = await cards.count();
  expect(before).toBeGreaterThan(0);

  // Filter to a nonsense brand: grid empties, reset restores.
  await page.getByTestId("filter-brand").fill("no-such-brand-xyz");
  await page.getByTestId("filter-apply").click();
  await expect(page.getByTestId("catalog-empty")).toBeVisible();
  await page.getByTestId("filter-reset").click();
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  // Product page shows details.
  await page.getByTestId("product-card").first().getByRole("link").click();
  await expect(page).toHaveURL(/\/product\//);
  await expect(page.getByTestId("product-detail")).toBeVisible();
  await expect(page.getByTestId("product-price")).toBeVisible();

  // Vibe recommendations show cards.
  await page.goto("/vibe");
  await page.getByTestId("vibe-text").fill("cozy date dry red gift");
  await page.getByTestId("vibe-submit").click();
  await expect(page.getByTestId("vibe-results")).toBeVisible();
  await expect(page.getByTestId("vibe-card").first()).toBeVisible();

  // Login link works.
  await page.goto("/");
  await page.getByTestId("nav-login").click();
  await expect(page).toHaveURL(/\/login/);
});
