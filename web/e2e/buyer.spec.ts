import { expect, test } from "@playwright/test";

function uniqueEmail(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
}

interface CatalogPageBody {
  items: { id: string }[];
}

interface OrderCreated {
  id: string;
}

interface SessionTokens {
  access_token: string;
}

test("buyer: register, cart qty, checkout create+pay, orders show paid, cancel second", async ({
  page,
  request,
}) => {
  const email = uniqueEmail("buyer");
  const password = "password123";
  await page.goto("/register");
  await page.getByTestId("register-email").fill(email);
  await page.getByTestId("register-password").fill(password);
  await page.getByTestId("register-submit").click();
  await expect(page).toHaveURL("/");
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  // Add product to cart with qty 2.
  await page.getByTestId("product-card").first().getByRole("link").click();
  await expect(page.getByTestId("product-detail")).toBeVisible();
  await page.getByTestId("incr").click();
  await expect(page.getByTestId("qty")).toHaveText("2");
  await page.getByTestId("add-to-cart").click();
  await expect(page.getByRole("status")).toContainText("Добавлено");

  // Checkout: add address inline, create order, stub-pay, confirm.
  await page.goto("/checkout");
  await expect(page.getByTestId("checkout-form")).toBeVisible();
  await page.getByRole("button", { name: "Новый адрес" }).click();
  await page.getByLabel("Название").fill("Дом");
  await page.getByLabel("Адрес").first().fill("ул. Тестовая, 1");
  await page.getByLabel("Город").fill("Москва");
  await page.getByRole("button", { name: "Создать заказ" }).click();
  await expect(page.getByTestId("checkout-pay")).toBeVisible();
  await page.getByRole("button", { name: "Оплатить (stub)" }).click();
  await page.getByRole("button", { name: "Я оплатил" }).click();
  await expect(page).toHaveURL(/\/orders\/[^/]+$/, { timeout: 15_000 });

  const firstOrderId = page.url().split("/").pop() ?? "";
  expect(firstOrderId.length).toBeGreaterThan(0);

  // Orders list shows the paid order.
  await page.goto("/orders");
  await expect(page.getByRole("heading", { name: "Заказы" })).toBeVisible();
  await expect(page.getByTestId(`order-row-${firstOrderId}`)).toContainText("paid");

  // Second order via API (cart is empty after first checkout): create + cancel.
  const tokens = await page.evaluate<SessionTokens>(() => {
    const raw = localStorage.getItem("alkogoose.session.v1") ?? "{}";
    const parsed: unknown = JSON.parse(raw);
    if (parsed && typeof parsed === "object" && "access_token" in parsed) {
      return { access_token: String(parsed.access_token) };
    }
    return { access_token: "" };
  });
  expect(tokens.access_token.length).toBeGreaterThan(0);
  const auth = { Authorization: `Bearer ${tokens.access_token}` };
  const catalog = await request.get("/v1/catalog?page_size=1", { headers: auth });
  expect(catalog.ok()).toBeTruthy();
  const catalogBody: CatalogPageBody = await catalog.json();
  const productId = catalogBody.items[0]?.id;
  expect(productId).toBeTruthy();

  const putCart = await request.put("/v1/cart", {
    headers: auth,
    data: { items: [{ product_id: productId, qty: 1 }] },
  });
  expect(putCart.ok()).toBeTruthy();

  const created = await request.post("/v1/orders", {
    headers: auth,
    data: { address_line: "ул. Тестовая, 1", slot: "10:00–12:00" },
  });
  expect(created.status()).toBe(201);
  const orderCreated: OrderCreated = await created.json();
  const secondId = orderCreated.id;
  expect(secondId).toBeTruthy();

  await page.goto(`/orders/${secondId}`);
  await expect(page.getByTestId("order-detail")).toContainText(secondId.slice(0, 8));
  await page.getByTestId("order-cancel").click();
  await page.getByRole("button", { name: "Подтвердить" }).click();
  await expect(page.getByTestId("order-detail")).toContainText("cancelled");
});
