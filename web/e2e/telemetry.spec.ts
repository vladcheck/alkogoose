import { expect, test, type ConsoleMessage } from "@playwright/test";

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
  // The dev-server gateway serves the default config
  // (otlpEndpoint http://localhost:4318): telemetry initializes even though
  // no collector listens there — the app must be unaffected. SENTRY_DSN is
  // unset, so sentryDsn arrives empty and Sentry init is skipped entirely
  // (#72): the app is fully functional with the empty-DSN dev default.
  const pageErrors: string[] = [];
  page.on("pageerror", (error: Error) => pageErrors.push(error.message));
  await page.goto("/");
  await expect(page.getByTestId("catalog-grid")).toBeVisible();
  await expect(page).toHaveTitle(/Алкогусь/);

  // A synthetic window error with no Sentry SDK to catch it must not
  // become an uncaught page error or crash the app (root boundary hooks
  // capture it).
  await page.evaluate(() => {
    const smoke = new Error("e2e-no-dsn-dispatch");
    window.dispatchEvent(new ErrorEvent("error", { error: smoke, message: smoke.message }));
  });
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  // Telemetry init completes before first render (main.tsx awaits it), so
  // every /v1 request carries a valid W3C traceparent. Trigger a fresh
  // catalog request via the brand filter (guest.spec.ts flow) and wait for
  // its response, then read the request's traceparent.
  const filtered = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/v1/catalog",
  );
  await page.getByTestId("filter-brand").fill("no-such-brand-xyz");
  await page.getByTestId("filter-apply").click();
  expect(isTraceparent((await filtered).request().headers()["traceparent"] ?? null)).toBe(true);

  expect(pageErrors).toEqual([]);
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

test("telemetry: fake sentryDsn — sdk reports, transport failures swallowed", async ({ page }) => {
  const errors: ConsoleMessage[] = [];
  const pageErrors: string[] = [];
  page.on("console", (message: ConsoleMessage) => errors.push(message));
  page.on("pageerror", (error: Error) => pageErrors.push(error.message));

  // Well-formed but unroutable DSN (.invalid TLD never resolves): the SDK
  // must initialize from the runtime config, capture an error, and swallow
  // its own transport failure — nothing may surface in the page.
  await page.route("**/telemetry-config", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        sentryDsn: "https://e2efake@o12345.ingest.invalid/1234",
        otlpEndpoint: "",
        sampleRate: 1,
      }),
    }),
  );

  await page.goto("/");
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  // A synthetic window error event is captured by the SDK's global handler
  // without becoming an uncaught page error. Wait for the envelope POST:
  // its issuance proves Sentry booted from the runtime config (there is no
  // baked DSN in the bundle) and the capture pipeline fired.
  const envelope = page.waitForRequest((request) =>
    /o12345\.ingest\.invalid\/api\/1234\/envelope/.test(request.url()),
  );
  await page.evaluate(() => {
    const smoke = new Error("e2e-sentry-fake-dsn");
    window.dispatchEvent(new ErrorEvent("error", { error: smoke, message: smoke.message }));
  });
  const sent = await envelope;
  expect(sent.method()).toBe("POST");
  expect(sent.postData() ?? "").toContain("e2e-sentry-fake-dsn");

  // The DSN host never resolves; the transport swallows the failure and the
  // app keeps working (filter flow from guest.spec.ts).
  await page.getByTestId("filter-brand").fill("no-such-brand-xyz");
  await page.getByTestId("filter-apply").click();
  await expect(page.getByTestId("catalog-empty")).toBeVisible();
  await page.getByTestId("filter-reset").click();
  await expect(page.getByTestId("catalog-grid")).toBeVisible();

  expect(pageErrors).toEqual([]);
  expect(appConsoleErrors(errors)).toEqual([]);
});
