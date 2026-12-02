import { expect, test } from "@playwright/test";

test("guards: guest cart redirects to login, buyer admin blocked, bad token forces login", async ({
  page,
}) => {
  // Guest visiting /cart lands on /login?next=.
  await page.goto("/cart");
  await expect(page).toHaveURL(/\/login\?next=/);
  await expect(page.getByTestId("login-email")).toBeVisible();

  // Register a buyer, then try the admin page: bounced to /.
  const email = `guard-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
  await page.goto("/register");
  await page.getByTestId("register-name").fill("E2E Buyer");
  await page.getByTestId("register-email").fill(email);
  await page.getByTestId("register-birthdate").fill("1990-01-01");
  await page.getByTestId("register-password").fill("password123");
  await page.getByTestId("register-submit").click();
  await expect(page).toHaveURL("/");

  await page.goto("/admin/users");
  await expect(page).toHaveURL(/\/\?notice=forbidden|\/$/);

  // Expired/garbage token: seed localStorage with junk, visit /profile → login.
  await page.evaluate(() => {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "garbage", refresh_token: "garbage" }),
    );
  });
  await page.goto("/profile");
  await expect(page).toHaveURL(/\/login/);
});
