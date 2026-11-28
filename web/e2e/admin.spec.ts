import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

function uniqueEmail(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
}

async function loginAs(page: Page, email: string, password: string): Promise<void> {
  await page.goto("/login");
  await page.getByTestId("login-email").fill(email);
  await page.getByTestId("login-password").fill(password);
  await page.getByTestId("login-submit").click();
  await expect(page).toHaveURL("/");
}

test("admin: role assign+revert, product create+patch, order status+refund", async ({ page }) => {
  const buyerEmail = uniqueEmail("rolebuyer");
  await page.goto("/register");
  await page.getByTestId("register-email").fill(buyerEmail);
  await page.getByTestId("register-password").fill("password123");
  await page.getByTestId("register-submit").click();
  await expect(page).toHaveURL("/");
  // Log out the buyer so we can log in as admin (clear session, reload as guest).
  await page.evaluate(() => localStorage.clear());
  await page.goto("/");
  await expect(page.getByTestId("nav-login")).toHaveText("Войти");

  await loginAs(page, "admin@alkogoose.local", "admin123");

  // Role assign + revert for the buyer user.
  await page.goto("/admin/users");
  await expect(page.getByTestId("admin-users-table")).toBeVisible();
  const row = page.locator("tr", { hasText: buyerEmail });
  await expect(row).toBeVisible();
  await row.getByTestId("role-select").selectOption("admin");
  await page.getByTestId("role-confirm").click();
  await expect(row).toContainText("admin");
  await expect(page.getByTestId("role-confirm")).toBeHidden({ timeout: 15000 });
  // Revert to buyer.
  await row.getByTestId("role-select").selectOption("buyer");
  await page.getByTestId("role-confirm").click();
  await expect(page.getByTestId("role-confirm")).toBeHidden({ timeout: 15000 });
  await page.reload();
  await expect(page.getByTestId("admin-users-table")).toBeVisible();
  const sku = `E2E-${Date.now()}`;
  await page.goto("/admin/products");
  await page.getByTestId("product-new").click();
  await page.getByTestId("product-sku").fill(sku);
  await page.getByTestId("product-name").fill(`E2E Product ${sku}`);
  await page.getByTestId("product-kind").selectOption("wine");
  await page.getByTestId("product-price").fill("99900");
  await page.getByTestId("product-submit").click();
  await expect(page.getByTestId("admin-products-table")).toContainText(sku);

  const productRow = page.locator("tr", { hasText: sku });
  await productRow.getByTestId("product-edit").click();
  await page.getByTestId("product-name").fill(`E2E Product ${sku} patched`);
  await page.getByTestId("product-submit").click();
  await expect(page.getByTestId("admin-products-table")).toContainText("patched");

  // Order status + refund: buyer creates + pays, admin mutates.
  await page.evaluate(() => localStorage.clear());
  await page.goto("/");
  await loginAs(page, buyerEmail, "password123");
  await page.goto("/");
  await page.getByTestId("product-card").first().getByRole("link").click();
  await page.getByTestId("add-to-cart").click();
  await expect(page.getByRole("status")).toContainText("Добавлено");
  await page.goto("/checkout");
  await expect(page.getByTestId("checkout-form")).toBeVisible();
  await page.getByRole("button", { name: "Новый адрес" }).click();
  await page.getByLabel("Название").fill("Дом");
  await page.getByLabel("Адрес").first().fill("ул. Админская, 1");
  await page.getByRole("button", { name: "Создать заказ" }).click();
  // The default slot may be occupied by an earlier suite run (slots are
  // global); if the busy banner appears, take the suggested slot and retry.
  await expect(
    page.getByTestId("slot-busy-banner").or(page.getByTestId("checkout-pay")).first(),
  ).toBeVisible({ timeout: 15_000 });
  if (
    await page
      .getByTestId("slot-busy-banner")
      .isVisible()
      .catch(() => false)
  ) {
    await page.getByTestId("use-suggested-slot").click();
    await page.getByRole("button", { name: "Создать заказ" }).click();
  }
  await expect(page.getByTestId("checkout-pay")).toBeVisible();
  await page.getByRole("button", { name: "Оплатить (stub)" }).click();
  await page.getByRole("button", { name: "Я оплатил" }).click();
  await expect(page).toHaveURL(/\/orders\/[^/]+$/, { timeout: 15_000 });
  const orderId = page.url().split("/").pop() ?? "";
  expect(orderId.length).toBeGreaterThan(0);

  await page.evaluate(() => localStorage.clear());
  await page.goto("/");
  await loginAs(page, "admin@alkogoose.local", "admin123");

  await page.goto("/admin/orders");
  await page.getByTestId("order-id-input").fill(orderId);
  await page.getByTestId("status-select").selectOption("delivering");
  await page.getByTestId("status-submit").click();
  await expect(page.getByTestId("order-result")).toContainText("delivering");

  await page.getByTestId("refund-amount").fill("");
  await page.getByTestId("refund-submit").click();
  await page.getByTestId("refund-confirm").click();
  await expect(page.getByTestId("refund-result")).toContainText("refunded");
});
