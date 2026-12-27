import { readdirSync } from "node:fs";
import { defineConfig } from "@playwright/test";

// The walks through the example bakery, in a real browser against the real
// program: `make e2e`. Each file has a program of its own, so the files run
// side by side and no walk stumbles over what another one did.
// PORT and HR (another program) let several checkouts run side by side.
const from = Number(process.env.PORT ?? 8099);
const files = readdirSync("e2e").filter((f) => f.endsWith(".spec.ts")).sort();
// Whoever names files gets only their programs: each takes three seconds to begin.
const asked = process.argv.filter((a) => a.endsWith(".spec.ts")).map((a) => a.split("/").at(-1)!);
const at = (i: number) => `http://localhost:${from + i}`;
export default defineConfig({
  testDir: "e2e",
  workers: process.env.CI ? 4 : 3,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: { locale: "de-DE", timezoneId: "Europe/Berlin", contextOptions: { reducedMotion: "reduce" }, launchOptions: { executablePath: process.env.CHROMIUM || undefined } },
  projects: files.map((f, i) => ({ name: f.replace(".spec.ts", ""), testMatch: f, use: { baseURL: at(i) } })),
  // `npm run e2e` builds the program first, and its PDF reader as the image does: the first paper would wait five seconds for it.
  webServer: files.map((f, i) => [f, i] as const).filter(([f]) => !asked.length || asked.includes(f)).map(([, i]) => ({ command: `${process.env.HR ?? "node_modules/.cache/hr"} demo --port ${from + i}`, url: `${at(i)}/healthz`, reuseExistingServer: false, timeout: 60_000, env: { PORT: String(from + i) } })),
});
