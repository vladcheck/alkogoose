import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: "http://localhost:18180",
  },
  webServer: {
    command:
      "PORT=18180 JWT_SECRET=e2e-test-secret WEBHOOK_SECRET=e2e SEED_ADMIN=1 go run ./cmd/gateway",
    cwd: "..",
    reuseExistingServer: !process.env["CI"],
    timeout: 120_000,
    env: {
      PORT: "18180",
      JWT_SECRET: "e2e-test-secret",
      WEBHOOK_SECRET: "e2e",
      SEED_ADMIN: "1",
      ALKO_GOOSE_WEB_DIR: "web/dist",
    },
  },
  projects: [{ name: "chromium" }],
});
