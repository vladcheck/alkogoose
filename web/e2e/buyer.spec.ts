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

interface SlotBusyBody {
  code: string;
  suggested_slot: string;
}

function isSlotBusyBody(value: unknown): value is SlotBusyBody {
  if (typeof value !== "object" || value === null) return false;
  if (!("code" in value) || !("suggested_slot" in value)) return false;
  return typeof value.code === "string" && typeof value.suggested_slot === "string";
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
  await page.getByTestId("register-name").fill("E2E Buyer");
  await page.getByTestId("register-email").fill(email);
  await page.getByTestId("register-birthdate").fill("1990-01-01");
  await page.getByTestId("register-password").fill(password);
  await page.getByTestId("register-submit").click();
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  // Year pair: fill min/max text inputs and confirm the URL syncs on Apply, then reset clears.
  await page.getByTestId("filter-min-vintage").fill("1990");
  await page.getByTestId("filter-max-vintage").fill("2000");
  await expect(page.getByTestId("filter-max-vintage")).toHaveValue("2000");
  await page.getByTestId("filter-apply").click();
  await expect(page).toHaveURL(/min_vintage=1990/);
  await expect(page).toHaveURL(/max_vintage=2000/);
  await page.getByTestId("filter-reset").click();
  await expect(page.getByTestId("filter-min-vintage")).toHaveValue("");
  await expect(page.getByTestId("filter-max-vintage")).toHaveValue("");
  await expect(page).toHaveURL(/^(?!.*vintage).*/);
  // Click through to the product on the pristine grid (no filters set).
  await page.goto("/");
  await expect(page.getByTestId("product-card").first()).toBeVisible();
  await page.getByTestId("product-card").first().getByRole("link").click();
  await expect(page.getByTestId("product-detail")).toBeVisible();
  await page.getByTestId("incr").click();
  await expect(page.getByTestId("qty")).toHaveText("2");
  await page.getByTestId("add-to-cart").click();
  // No shop picked yet: the shared picker opens, picking replays the add.
  await expect(page.getByTestId("shop-picker")).toBeVisible();
  await page
    .getByTestId("shop-picker-list")
    .getByRole("button", { name: "Выбрать" })
    .first()
    .click();
  await expect(page.getByRole("status")).toContainText("Добавлено");
  // Checkout: add address inline, create order, stub-pay, confirm.
  await page.goto("/checkout");
  await expect(page.getByTestId("checkout-form")).toBeVisible();
  // Checkout carries no address inputs (pickup comes from the picked shop snapshot).
  await page.getByRole("button", { name: "Создать заказ" }).click();
  // Slots are global: a parallel suite run may occupy the default slot.
  // If the busy banner appears, take the suggested slot and retry.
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
  const productId = catalogBody.items.length > 0 ? catalogBody.items[0].id : undefined;
  expect(productId).toBeTruthy();

  const putCart = await request.put("/v1/cart", {
    headers: auth,
    data: { items: [{ product_id: productId, qty: 1 }] },
  });
  expect(putCart.ok()).toBeTruthy();

  // Order path carries no address (pickup snapshot comes from the picked shop).
  const created = await request.post("/v1/orders", {
    headers: auth,
    data: { slot: "14:00–16:00" },
  });
  expect(created.status()).toBe(201);
  const orderCreated: OrderCreated = await created.json();
  const secondId = orderCreated.id;
  expect(secondId).toBeTruthy();

  // Slot busy: reusing the same slot conflicts → 409 with suggested_slot.
  const busyRes = await request.post("/v1/orders", {
    headers: auth,
    data: { slot: "14:00–16:00" },
  });
  expect(busyRes.status()).toBe(409);
  const busyJson: unknown = await busyRes.json();
  if (!isSlotBusyBody(busyJson)) throw new Error("expected slot_busy error body");
  expect(busyJson.code).toBe("slot_busy");
  expect(busyJson.suggested_slot).toBeTruthy();

  // Vintage filter round-trips through the catalog API.
  const vintage = await request.get("/v1/catalog?min_vintage=2015&max_vintage=2015", {
    headers: auth,
  });
  expect(vintage.ok()).toBeTruthy();

  await page.goto(`/orders/${secondId}`);
  await expect(page.getByTestId("order-detail")).toContainText(secondId.slice(0, 8));
  await page.getByTestId("order-cancel").click();
  await page.getByRole("button", { name: "Подтвердить" }).click();
  await expect(page.getByTestId("order-detail")).toContainText("cancelled");
});
