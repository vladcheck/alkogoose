import { expect, test, type ConsoleMessage, type Request } from "@playwright/test";

// Ticket #71 acceptance: the SPA initializes OTel JS from the gateway's
// runtime config, stamps W3C traceparent on same-origin /v1 fetches, and
// degrades silently when telemetry is misconfigured.

/**
 * The app's own console must stay clean; resource-load noise (a dead collector URL, refused
 * connections) is environmental, not app spam.
 */
function appConsoleErrors(messages: ConsoleMessage[]): string[] {
  return messages
    .filter((message) => message.type() === "error")
    .filter((message) => !/net::|Failed to load resource/i.test(message.text()))
    .map((message) => message.text());
}

/** Validates a W3C traceparent header value. */
function isTraceparent(value: string | null): boolean {
  return value !== null && /^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$/.test(value);
}

test("telemetry: app works, /v1 fetches carry traceparent", async ({ page }) => {
  const traceparentRequests: Request[] = [];
  page.on("request", (request: Request) => {
    if (new URL(request.url()).pathname.startsWith("/v1/")) traceparentRequests.push(request);
  });

  // The dev-server gateway serves the default config
  // (otlpEndpoint http://localhost:4318): telemetry initializes even though
  // no collector listens there — the app must be unaffected.
  await page.goto("/");
  await expect(page.getByTestId("catalog-grid")).toBeVisible();
  await expect(page).toHaveTitle(/Алкогусь/);

  // The very first fetch may race the async config fetch; any /v1 request
  // after init must carry a valid W3C traceparent. Trigger a fresh catalog
  // request via the brand filter (guest.spec.ts flow).
  await page.getByTestId("filter-brand").fill("no-such-brand-xyz");
  await page.getByTestId("filter-apply").click();
  const filtered = traceparentRequests.find((request) => request.url().includes("/v1/catalog"));
  expect(filtered).toBeTruthy();
  expect(isTraceparent(filtered?.headers()["traceparent"] ?? null)).toBe(true);
});

test("telemetry: broken otlpEndpoint — app still works and stays silent", async ({ page }) => {
  const errors: ConsoleMessage[] = [];
  const pageErrors: string[] = [];
  page.on("console", (message: ConsoleMessage) => errors.push(message));
  page.on("pageerror", (error: Error) => pageErrors.push(error.message));

  // Serve a config whose collector URL refuses connections: telemetry is
  // unusable but must not degrade the app or spam the console.
  await page.route("**/telemetry-config", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ sentryDsn: "", otlpEndpoint: "http://127.0.0.1:9", sampleRate: 1 }),
    }),
  );

  await page.goto("/");
  await expect(page.getByTestId("catalog-grid")).toBeVisible();
  await page.getByTestId("filter-brand").fill("no-such-brand-xyz");
  await page.getByTestId("filter-apply").click();
  await expect(page.getByTestId("catalog-empty")).toBeVisible();
  await page.getByTestId("filter-reset").click();
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  expect(pageErrors).toEqual([]);
  expect(appConsoleErrors(errors)).toEqual([]);
});

test("telemetry: config route failure — app still works and stays silent", async ({ page }) => {
  const errors: ConsoleMessage[] = [];
  const pageErrors: string[] = [];
  page.on("console", (message: ConsoleMessage) => errors.push(message));
  page.on("pageerror", (error: Error) => pageErrors.push(error.message));

  await page.route("**/telemetry-config", (route) => route.fulfill({ status: 500, body: "" }));

  await page.goto("/");
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  expect(pageErrors).toEqual([]);
  expect(appConsoleErrors(errors)).toEqual([]);
});
