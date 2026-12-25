import { defineConfig } from "@playwright/test";

// The walk through the example bakery, in a real browser against the real
// program. It builds what it needs: `make e2e`.
// PORT lets several checkouts run side by side.
const at = `http://localhost:${process.env.PORT ?? 8099}`;
export default defineConfig({
  testDir: "e2e",
  // The walk goes one step after the other in one worker, the looks beside it only read.
  workers: 3,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: { baseURL: at, locale: "de-DE", timezoneId: "Europe/Berlin", contextOptions: { reducedMotion: "reduce" }, launchOptions: { executablePath: process.env.CHROMIUM || undefined } },
  webServer: { command: `go run . demo --port ${new URL(at).port}`, url: `${at}/healthz`, reuseExistingServer: false, timeout: 120_000 },
});
