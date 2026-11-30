import { defineConfig } from "@playwright/test";
import { randomBytes } from "node:crypto";
import { writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

// The e2e gateway needs seed passwords shared with the specs, but no secret
// may be committed: generate per-run values and share them via a temp file
// (workers inherit E2E_SEED_FILE from the runner environment).
const seedFile = join(tmpdir(), `alkogoose-e2e-seed-${process.pid}.json`);
const seedPasswords = {
  SEED_ADMIN_PASSWORD: randomBytes(16).toString("hex"),
  SEED_BUYER_PASSWORD: randomBytes(16).toString("hex"),
};
writeFileSync(seedFile, JSON.stringify(seedPasswords));
process.env.E2E_SEED_FILE = seedFile;
export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: { baseURL: "http://localhost:18180" },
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
      ...seedPasswords,
      ALKO_GOOSE_WEB_DIR: "web/dist",
    },
  },
  projects: [{ name: "chromium" }],
});
