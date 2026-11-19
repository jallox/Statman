import path from "node:path";
import { defineConfig, devices } from "@playwright/test";
import type { PlaywrightTestConfig } from "@playwright/test";

type WebServerConfig = Exclude<NonNullable<PlaywrightTestConfig["webServer"]>, unknown[]>;

const baseURL = process.env.STATMAN_E2E_BASE_URL ?? "http://127.0.0.1:8080";
const fixturePort = Number(process.env.STATMAN_E2E_FIXTURE_PORT ?? 8099);
const fixtureURL = `http://127.0.0.1:${fixturePort}`;
const autostartServer = (process.env.STATMAN_E2E_AUTOSTART ?? "1") !== "0";

const webServer: WebServerConfig[] = [
  {
    command: "node fixtures/server/server.mjs",
    url: `${fixtureURL}/health`,
    reuseExistingServer: true,
    timeout: 30_000,
    env: { FIXTURE_PORT: String(fixturePort) },
  },
];

if (autostartServer) {
  const env: Record<string, string> = {
    STATMAN_HTTP_ADDR: new URL(baseURL).host,
    STATMAN_PUBLIC_URL: baseURL,
    STATMAN_COOKIE_SECURE: "false",
    STATMAN_AUTO_MIGRATE: "true",
    STATMAN_SSRF_ALLOW_PRIVATE: "true",
    STATMAN_SESSION_SECRET:
      process.env.STATMAN_SESSION_SECRET ?? "statman-e2e-session-secret-at-least-32-bytes",
    STATMAN_SEED_ADMIN_EMAIL: process.env.STATMAN_E2E_EMAIL ?? "admin@example.com",
    STATMAN_SEED_ADMIN_PASSWORD: process.env.STATMAN_E2E_PASSWORD ?? "statman-e2e-password",
  };
  if (process.env.STATMAN_DATABASE_URL) {
    env.STATMAN_DATABASE_URL = process.env.STATMAN_DATABASE_URL;
  }
  webServer.push({
    command: process.env.STATMAN_E2E_SERVER_CMD ?? "go run ./apps/server/cmd/statman serve",
    cwd: path.resolve(__dirname, "..", ".."),
    url: `${baseURL}/healthz`,
    reuseExistingServer: true,
    timeout: 180_000,
    env,
  });
}

export default defineConfig({
  testDir: ".",
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 15_000 },
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL,
    trace: "on-first-retry",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer,
});
