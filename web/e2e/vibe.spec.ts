import { expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";

// Enable live checks only with a seeded PostgreSQL catalog and TEI.
const endpoint = "**/v1/vibe/recommendations";
const emptyResult = {
  request_id: "test",
  status: "no_match",
  summary: ["вино", "без: вино"],
  items: [],
  message: "Товаров в этом бюджете нет",
};
const match = {
  request_id: "test",
  status: "matched",
  summary: ["сухое"],
  shop: { id: "shop", name: "Тестовый магазин" },
  items: [
    {
      card: {
        id: "product-1",
        name: "Тестовое вино",
        kind: "wine",
        brand: "Тест",
        price: { amount_minor: 120000, currency: "RUB" },
        in_stock: true,
        stock_qty: 2,
      },
      reason: "Вкус: сухое",
      score: 0.9,
    },
  ],
};

test("guest can edit an empty result using the keyboard", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  let calls = 0;
  await page.route(endpoint, async (route) => {
    calls++;
    await route.fulfill({ json: calls === 1 ? emptyResult : match });
  });
  await page.goto("/vibe");
  const input = page.getByRole("textbox", { name: /ваш вайб/i });
  const submit = page.getByRole("button", { name: "Подобрать" });
  await expect(page.locator("textarea")).toHaveCount(1);
  await expect(submit).toBeInViewport();
  await expect(page.locator("select")).toHaveCount(0);
  await input.focus();
  await page.keyboard.type("кино дома");
  await page.keyboard.press("Tab");
  await expect(submit).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("vibe-results")).toContainText(emptyResult.message);
  await expect(page.getByText("вино · без: вино", { exact: true })).toHaveCount(0);
  await expect(input).toHaveValue("кино дома");
  await input.fill("кино дома, сухое вино");
  await submit.click();
  const results = page.getByTestId("vibe-results");
  await expect(results.locator("xpath=ancestor::*[@aria-live='polite']")).toHaveCount(1);
  await expect(results).toContainText("Тестовое вино");
  await expect(results).toContainText(/1\s?200/);
  await expect(results).toContainText("2 шт.");
  await expect(results).toContainText("Вкус: сухое");
  await expect(results.getByRole("link", { name: "Тестовое вино" })).toHaveAttribute(
    "href",
    "/product/product-1",
  );
});

test("loading and retry are announced", async ({ page }) => {
  let calls = 0;
  let release!: () => void;
  const waiting = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(endpoint, async (route) => {
    calls++;
    if (calls === 1) {
      await waiting;
      await route.fulfill({ status: 500, json: { message: "error" } });
    } else await route.fulfill({ json: match });
  });
  await page.goto("/vibe");
  await page.getByTestId("vibe-text").fill("сухое вино");
  await page.getByTestId("vibe-submit").click();
  await expect(page.getByRole("status")).toContainText("Подбираем");
  release();
  await page.getByRole("button", { name: /повтор/i }).click();
  await expect(page.getByTestId("vibe-results")).toContainText("Тестовое вино");
  await expect(page.getByTestId("vibe-text")).toHaveValue("сухое вино");
});

test("live recommendations enforce constraints and shop availability", async ({ request }) => {
  test.skip(process.env["VIBE_E2E_LIVE"] !== "1", "requires a seeded PostgreSQL test server");
  async function recommend(vibe_text: string, shop_id?: string): Promise<any> {
    const response = await request.post("/v1/vibe/recommendations", {
      data: { vibe_text, limit: 3, ...(shop_id ? { shop_id } : {}) },
    });
    expect(response.ok()).toBeTruthy();
    return response.json();
  }
  const shops = (await (await request.get("/v1/shops")).json()).shops;
  expect(shops.length).toBeGreaterThan(0);
  const scoped = await recommend(
    "Кино дома, хочется чего-то лёгкого и сухого, до 1 500 ₽",
    shops[0].id,
  );
  expect(scoped.status).toBe("matched");
  expect(scoped.shop.id).toBe(shops[0].id);
  expect(scoped.items.length).toBeGreaterThan(0);
  expect(scoped.items.length).toBeLessThanOrEqual(3);
  for (const { card, reason } of scoped.items) {
    expect(card.in_stock).toBe(true);
    expect(card.stock_qty).toBeGreaterThan(0);
    expect(card.price.amount_minor).toBeLessThanOrEqual(150000);
    expect(reason.length).toBeGreaterThan(0);
  }
  const weak = await recommend("пиво крепостью не более 5%");
  expect(weak.status).toBe("matched");
  for (const { card } of weak.items) expect(card.abv_bp).toBeLessThanOrEqual(500);
  const noBeer = await recommend("что-нибудь для вечеринки без пива");
  expect(noBeer.status).toBe("matched");
  for (const { card } of noBeer.items) expect(card.kind).not.toBe("beer");
  expect((await recommend("пиво до 1 рубля")).status).toBe("no_match");
  const gibberish = await recommend("бла бла бла");
  expect(gibberish.status).toBe("matched");
  expect(gibberish.items).toHaveLength(3);
  expect(new Set(gibberish.items.map((item: any) => item.card.kind)).size).toBe(3);
  const invalid = await request.post("/v1/vibe/recommendations", {
    data: { vibe_text: "сухое вино", shop_id: "00000000-0000-0000-0000-000000000000" },
  });
  expect(invalid.status()).toBe(400);
  const dry = await recommend("сухой сидр");
  const sweet = await recommend("сладкий сидр");
  expect(dry.status).toBe("matched");
  expect(sweet.status).toBe("matched");
  expect(dry.items.map((item: any) => item.card.id)).not.toEqual(
    sweet.items.map((item: any) => item.card.id),
  );
  const rain1 = await recommend("дождливый вечер кино дома сухое");
  const rain2 = await recommend("за окном дождь, посмотреть фильм, хочется сухого");
  const ids = new Set(rain1.items.map((item: any) => item.card.id));
  expect(rain2.items.some((item: any) => ids.has(item.card.id))).toBe(true);
  const whisky = await recommend("крепкий виски в подарок");
  const beer = await recommend("легкое пиво для футбола");
  expect(whisky.items.map((item: any) => item.card.id)).not.toEqual(
    beer.items.map((item: any) => item.card.id),
  );
});

test("typo request returns verified non-alcoholic products from the selected shop", async ({
  page,
  request,
}) => {
  const seed = JSON.parse(readFileSync(process.env["E2E_SEED_FILE"] ?? "", "utf8"));
  const login = await request.post("/v1/auth/login", {
    data: { email: "admin@alkogoose.local", password: seed.SEED_ADMIN_PASSWORD },
  });
  expect(login.ok()).toBeTruthy();
  const { access_token } = await login.json();
  const sku = `VIBE-ZERO-${Date.now()}-${Math.random().toString(36).slice(2)}`;
  const created = await request.post("/v1/admin/products", {
    headers: { Authorization: `Bearer ${access_token}` },
    data: {
      sku,
      name: "Плейрайт",
      kind: "beer",
      price: { amount_minor: 12345, currency: "RUB" },
      abv_bp: 0,
      abv_mode: "exact",
      non_alcoholic: true,
    },
  });
  expect(created.status()).toBe(201);
  const fixture = await created.json();

  await page.goto("/vibe");
  await page.getByRole("textbox", { name: /ваш вайб/i }).fill("хочу безалкоголького Плейрайт");
  const responsePromise = page.waitForResponse(
    (response) =>
      response.url().includes("/v1/vibe/recommendations") && response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Подобрать" }).click();
  const response = await responsePromise;
  expect(response.ok()).toBeTruthy();
  const result = await response.json();
  expect(result.status).toBe("matched");
  expect(result.items.length).toBeGreaterThan(0);
  expect(result.items.some(({ card }: { card: { id: string } }) => card.id === fixture.id)).toBe(
    true,
  );
  const results = page.getByTestId("vibe-results");
  await expect(results.getByTestId("vibe-card")).toHaveCount(result.items.length);
  await expect(results).toContainText("Плейрайт");
  for (const { card } of result.items) {
    expect(["exact", "max"]).toContain(card.abv_mode);
    expect(card.non_alcoholic).toBe(true);
    expect(card.abv_bp).toBeGreaterThanOrEqual(0);
    expect(card.abv_bp).toBeLessThanOrEqual(50);
    expect(card.stock_qty).toBeGreaterThan(0);
  }
});

test("contradictory non-alcoholic request shows an explanation without cards", async ({ page }) => {
  await page.goto("/vibe");
  await page.getByRole("textbox", { name: /ваш вайб/i }).fill("хочу безалкоголького, но крепче 5%");
  await page.getByRole("button", { name: "Подобрать" }).click();
  const results = page.getByTestId("vibe-results");
  await expect(results.getByTestId("vibe-empty-hint")).not.toBeEmpty();
  await expect(results.getByTestId("vibe-card")).toHaveCount(0);
});

test("excludes disliked drinks and explains an unverified condition", async ({ page }) => {
  await page.goto("/vibe");
  const input = page.getByRole("textbox", { name: /ваш вайб/i });
  const submit = page.getByRole("button", { name: "Подобрать" });
  const results = page.getByTestId("vibe-results");
  const cards = results.getByTestId("vibe-card");

  await input.fill("Терпеть не могу ликёры");
  await submit.click();
  await expect(cards.first()).toBeVisible();
  await expect(cards.filter({ hasText: /вид напитка:\s*лик[её]р/i })).toHaveCount(0);

  await input.fill("без молочных ингредиентов");
  await submit.click();
  await expect(results.getByTestId("vibe-empty-hint")).toContainText(/состав/i);
  await expect(cards).toHaveCount(0);
});
