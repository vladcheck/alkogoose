import { expect, test } from "@playwright/test";

test("buyer saves profile name and avatar, then reloads", async ({ page }) => {
  const email = `profile-${Date.now()}@example.com`;
  await page.goto("/register");
  await page.getByTestId("register-name").fill("Покупатель");
  await page.getByTestId("register-email").fill(email);
  await page.getByTestId("register-birthdate").fill("1990-01-01");
  await page.getByTestId("register-password").fill("password123");
  await page.getByTestId("register-submit").click();
  await expect(page.getByTestId("nav-profile")).toBeVisible();
  await page.getByTestId("nav-profile").click();
  await page.getByRole("button", { name: "Редактировать профиль" }).click();
  await page.getByLabel("Полное имя").fill("Новое имя");
  await page.getByLabel("Новый аватар").setInputFiles({
    name: "avatar.png",
    mimeType: "image/png",
    buffer: Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/rXcAAAAASUVORK5CYII=",
      "base64",
    ),
  });
  await page.getByRole("button", { name: "Сохранить" }).click();
  await expect(page.getByRole("heading", { name: "Новое имя" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Новое имя" })).toBeVisible();
  const avatar = page.getByTestId("user-profile-avatar");
  await expect(avatar).toHaveAttribute("src", /^\/v1\/uploads\/[^/]+\/blob$/);
  await expect(avatar).toHaveJSProperty("naturalWidth", 1);
});

for (const width of [360, 390]) {
  test(`mobile catalogue fits ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.goto("/");
    await expect(page.getByTestId("catalog-grid")).toBeVisible();
    await expect(page.getByTestId("nav-catalog")).toBeInViewport();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
  });
}
