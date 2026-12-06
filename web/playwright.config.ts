import { defineConfig } from "@playwright/test";
import { randomBytes } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { isRecord } from "./src/api/guards";

// The e2e gateway needs seed passwords shared with the specs, but no secret
// may be committed: generate per-run values and share them via a temp file
// (workers inherit E2E_SEED_FILE from the runner environment).
// The config module can be evaluated twice in one run (runner + worker);
// reuse a preset/existing file so both evaluations (and server + specs)
// always agree on the same passwords instead of clobbering each other.
const seedFile =
  process.env["E2E_SEED_FILE"] ?? join(tmpdir(), `alkogoose-e2e-seed-${process.pid}.json`);
let seedPasswords: { SEED_ADMIN_PASSWORD: string; SEED_BUYER_PASSWORD: string };
try {
  const parsed: unknown = JSON.parse(readFileSync(seedFile, "utf8"));
  if (
    !isRecord(parsed) ||
    typeof parsed["SEED_ADMIN_PASSWORD"] !== "string" ||
    typeof parsed["SEED_BUYER_PASSWORD"] !== "string" ||
    !parsed["SEED_ADMIN_PASSWORD"] ||
    !parsed["SEED_BUYER_PASSWORD"]
  ) {
    throw new Error("bad seed");
  }
  seedPasswords = {
    SEED_ADMIN_PASSWORD: parsed["SEED_ADMIN_PASSWORD"],
    SEED_BUYER_PASSWORD: parsed["SEED_BUYER_PASSWORD"],
  };
} catch {
  seedPasswords = {
    SEED_ADMIN_PASSWORD: randomBytes(16).toString("hex"),
    SEED_BUYER_PASSWORD: randomBytes(16).toString("hex"),
  };
  writeFileSync(seedFile, JSON.stringify(seedPasswords), { mode: 0o600 });
}
process.env["E2E_SEED_FILE"] = seedFile;
const externalBaseURL = process.env["E2E_BASE_URL"];
const baseURL = externalBaseURL ?? "http://127.0.0.1:18180";

export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: { baseURL },
  webServer: externalBaseURL
    ? undefined
    : {
        command:
          "PORT=18180 JWT_SECRET=e2e-test-secret WEBHOOK_SECRET=e2e SEED_ADMIN=1 go run ./cmd/gateway",
        cwd: "..",
        // Probe a real route: with no url Playwright starts tests as soon as
        // `go run` spawns, and the first goto races the compile step.
        url: `${baseURL}/telemetry-config`,
        reuseExistingServer: !process.env["CI"],
        timeout: 120_000,
        env: {
          PORT: "18180",
          JWT_SECRET: "e2e-test-secret",
          WEBHOOK_SECRET: "e2e",
          SEED_ADMIN: "1",
          ...seedPasswords,
          DATABASE_URL: process.env["E2E_DATABASE_URL"] ?? "",
          KAFKA_BROKERS: "",
          VIBE_TEI_URL: "",
          VIBE_LLM_BASE_URL: "",
          VIBE_LLM_API_KEY: "",
          VIBE_LLM_MODEL: "",
          ALKO_GOOSE_WEB_DIR: process.env["ALKO_GOOSE_WEB_DIR"] ?? "web/dist",
        },
      },
  projects: [{ name: "chromium" }],
});
