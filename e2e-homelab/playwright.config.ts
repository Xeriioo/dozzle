import path from "node:path";
import { defineConfig, devices } from "@playwright/test";

// Homelab smoke test: a built Dozzle binary against a fake Beszel hub and one
// real container. Kept apart from upstream's e2e/ (which needs docker compose
// and its own hostnames). Chromium only.
//
// Needs, before it runs: DOZZLE_BIN (path to the built binary) and a running
// docker container named smoke-web that logs a line every second.
const HUB_PORT = 18090;
const DOZZLE_PORT = 18080;
const HOST = "smoke-host";

export default defineConfig({
  testDir: ".",
  testMatch: "*.spec.ts",
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never", outputFolder: "playwright-report" }]] : "list",
  outputDir: "test-results",
  use: {
    baseURL: `http://127.0.0.1:${DOZZLE_PORT}`,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    storageState: {
      cookies: [],
      origins: [
        { origin: `http://127.0.0.1:${DOZZLE_PORT}`, localStorage: [{ name: "DOZZLE_SETUPSEEN", value: "true" }] },
      ],
    },
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } }],
  webServer: [
    {
      command: "node fake-hub.mjs",
      url: `http://127.0.0.1:${HUB_PORT}/api/health`,
      env: { HUB_PORT: String(HUB_PORT), SMOKE_HOST: HOST, SMOKE_CONTAINER: "smoke-web" },
      reuseExistingServer: false,
      timeout: 30_000,
    },
    {
      command: process.env.DOZZLE_BIN ?? path.resolve(process.cwd(), "dozzle"),
      url: `http://127.0.0.1:${DOZZLE_PORT}/healthcheck`,
      env: {
        DOZZLE_ADDR: `127.0.0.1:${DOZZLE_PORT}`,
        DOZZLE_HOSTNAME: HOST,
        DOZZLE_NO_ANALYTICS: "true",
        DOZZLE_DISABLE_SETUP_WIZARD: "true",
        DOZZLE_BESZEL_URL: `http://127.0.0.1:${HUB_PORT}`,
        DOZZLE_BESZEL_EMAIL: "smoke@example.com",
        DOZZLE_BESZEL_PASSWORD: "smoke-password",
        DOZZLE_LEVEL: "info",
      },
      reuseExistingServer: false,
      timeout: 60_000,
    },
  ],
});
