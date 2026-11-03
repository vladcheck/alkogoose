import { expect, test } from "@playwright/test";

function uniqueEmail(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
}

test("profile: login, patch name, address add+delete, avatar confirm, logout, delete account", async ({
  page,
}) => {
  const email = uniqueEmail("profile");
  await page.goto("/register");
  await page.getByTestId("register-email").fill(email);
  await page.getByTestId("register-password").fill("password123");
  await page.getByTestId("register-submit").click();
  await expect(page).toHaveURL("/");

  await page.goto("/me");
  await expect(page.getByRole("heading", { name: "Профиль" })).toBeVisible();

  // Patch display name.
  const nameInput = page.getByLabel("Полное имя");
  await nameInput.fill("Тестовый Покупатель");
  await page.getByTestId("profile-form").getByRole("button", { name: "Сохранить" }).click();
  await expect(nameInput).toHaveValue("Тестовый Покупатель");

  // Add address.
  await page.getByLabel("Название адреса").fill("Дом");
  await page.getByLabel("Адрес доставки").fill("ул. Примерная, 5");
  await page.getByLabel("Город").first().fill("Казань");
  await page.getByRole("button", { name: "Добавить адрес" }).click();
  const added = page.getByTestId("address-list").getByText(/ул\. Примерная, 5/);
  await expect(added).toBeVisible();

  // Delete address (two clicks: arm + confirm).
  const row = page.getByTestId("address-list").locator("li", { hasText: "ул. Примерная, 5" });
  await row.getByRole("button", { name: "Удалить" }).click();
  await row.getByRole("button", { name: "Подтвердить удаление" }).click();
  await expect(added).toBeHidden();

  // Avatar upload via stub (1x1 png): /v1/uploads create+confirm then patch.
  await page.setInputFiles('input[type="file"]', {
    name: "avatar.png",
    mimeType: "image/png",
    buffer: Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
      "base64",
    ),
  });
  await expect(page.getByTestId("avatar-upload").getByRole("img")).toBeVisible({ timeout: 15_000 });

  // Logout clears the session (nav flips to guest); landing page is / or /login.
  await page.getByRole("button", { name: "Выйти" }).click();
  await expect(page.getByTestId("nav-me")).toHaveText("Войти", { timeout: 15_000 });
  await expect(page).not.toHaveURL(/\/me$/);

  // Delete-account flow on a fresh user: confirm modal → 204 → guest + /.
  const delEmail = uniqueEmail("delaccount");
  await page.goto("/register");
  await page.getByTestId("register-email").fill(delEmail);
  await page.getByTestId("register-password").fill("password123");
  await page.getByTestId("register-submit").click();
  await expect(page).toHaveURL("/");
  await page.goto("/me");
  await expect(page.getByRole("heading", { name: "Профиль" })).toBeVisible();
  await page.getByTestId("delete-account").click();
  await page.getByTestId("delete-account-confirm").click();
  await expect(page).toHaveURL("/", { timeout: 15_000 });
  await expect(page.getByTestId("nav-me")).toHaveText("Войти", { timeout: 15_000 });
});
