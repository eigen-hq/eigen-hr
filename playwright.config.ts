import { defineConfig } from "@playwright/test";

// The walk through the example bakery, in a real browser against the real
// program. It builds what it needs: `make e2e`.
export default defineConfig({
  timeout: 12_000,
  testDir: "e2e",
  workers: 1,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: { baseURL: "http://localhost:8099", locale: "de-DE", timezoneId: "Europe/Berlin", contextOptions: { reducedMotion: "reduce" }, launchOptions: { executablePath: process.env.CHROMIUM || undefined } },
  webServer: { command: "go run . demo --port 8099", url: "http://localhost:8099/healthz", reuseExistingServer: false, timeout: 120_000 },
});
