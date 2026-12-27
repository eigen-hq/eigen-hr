// Every page as people meet it: at a desk and on a phone, in both tones, by
// keyboard, with a screen reader, with larger letters (WCAG 2.2 AA).
import { audit } from "@cell/ui/a11y";
import type { Locator, Page } from "@playwright/test";
import { day, expect, test } from "./as";

test.describe.configure({ mode: "parallel", timeout: 180_000 });
type Named = { id: string; name: string };
// The newest payslips are of the month before the one that is due, and that one is due from its 15th on.
const last = day(-14 - Number(day(-14).slice(8))).slice(0, 7);
const asker = (page: Page) => async (op: string, input = {}) => (await page.request.post(`/api/${op}`, { data: input })).json();
type Ask = ReturnType<typeof asker>;
const whoIs = async (ask: Ask, name: string) => (await ask("listStaff")).people.find((p: Named) => p.name === name).id as string;
const opening = async (ask: Ask) => (await ask("listJobs")).jobs.find((j: { state: string }) => j.state === "open") as { id: string; slug: string };
const applied = async (ask: Ask) => (await ask("listApplicants", { job: (await opening(ask)).id })).applicants[0].id as string;
const talks = async (ask: Ask) => {
  const person = await whoIs(ask, "Rita Sommer"), l = await ask("getOneOnOnes", { person });
  if (!l.now.length) await ask("askForOneOnOne", { with: l.ask[0].id });
  return ask("getOneOnOnes", { person });
};

/** The pages, a few to a test, and those that need something looked up first. */
const pages: Record<string, (string | ((ask: Ask) => Promise<string>))[]> = {
  "the day": ["/", "/time", "/time?account=1", "/plan", "/leave", "/team"],
  people: ["/people", "/people?view=tree", "/people?list=1", "/people?new=1", "/me", async (a) => `/people/${await whoIs(a, "Mia Novak")}`, async (a) => `/people/${await whoIs(a, "Uwe Lorenz")}`],
  proofs: ["/proofs", "/proofs?list=1", "/proofs?new=1", "/proofs?add=firstaid", "/read", "/accidents", async (a) => `/accidents/${(await a("listAccidents", { all: true })).accidents[0].id}`],
  hiring: ["/jobs", async (a) => `/jobs/${(await opening(a)).id}`, async (a) => `/applicants/${await applied(a)}`, async (a) => `/applicants/${await applied(a)}?meet=1`],
  pay: ["/payroll", "/payroll/raise", `/payroll/${last}`, async (a) => `/payslips/${(await a("getPayslips", { month: last })).slips[0].id}`, async (a) => `/confirmations/${(await a("listConfirmations", { person: await whoIs(a, "Sofia Marino") })).confirmations[0].id}`],
  "papers and talks": [async (a) => `/papers/${(await a("getPerson", { person: await whoIs(a, "Tom Brandt") })).papers.find((p: { kind: string }) => p.kind === "certificate").id}`, async (a) => `/oneonone/${(await talks(a)).now[0].id}`, async (a) => `/oneonone/${(await talks(a)).before[0].id}`],
  settings: ["/settings", async (a) => `/settings?clock=${(await a("openClock", { name: "Look" })).id}`],
};
/** People without an account see these; their own policy refuses even the style the audit adds. */
const open: ((ask: Ask) => Promise<string>)[] = [
  async () => "/join",
  async (a) => `/join/${(await opening(a)).slug}`,
  async (a) => new URL((await a("getInterviewLink", { id: await applied(a) })).url).pathname,
  async (a) => new URL((await a("newClockLink", { id: (await a("openClock", { name: "Wall" })).id })).url).pathname,
];
const over: [string, string, string][] = [
  ["Mia Novak", "Freie Tage", "leave"],
  ["Mia Novak", "Verlässt uns", "end"],
  ["Uwe Lorenz", "Auf Wunsch löschen", "forget"],
];

for (const phone of [false, true])
  test.describe(phone ? "phone" : "desk", () => {
    const size = { viewport: { width: phone ? 390 : 1280, height: phone ? 844 : 800 }, ...(phone ? { hasTouch: true, isMobile: true } : {}) };
    test.use(size);
    const look = async (page: Page, path: string) => {
      const wrong: string[] = [];
      page.on("pageerror", (e) => wrong.push(e.message));
      page.on("response", (r) => r.status() >= 400 && wrong.push(`${r.status()} ${r.url()}`));
      return [...(await audit(page, { name: path, path }, { phone, lang: "de" })), ...wrong];
    };
    const rita = async (page: Page, baseURL?: string) => (await page.context().addCookies([{ name: "as", value: "rita.sommer", url: baseURL! }]), asker(page));
    for (const [name, list] of Object.entries(pages))
      test(`${name} holds together`, async ({ page, baseURL }) => {
        const ask = await rita(page, baseURL), all = [];
        for (const p of list) all.push(...(await look(page, typeof p === "string" ? p : await p(ask))));
        expect(all).toEqual([]);
      });
    test("what people without an account see holds together", async ({ browser, page, baseURL }) => {
      const ask = await rita(page, baseURL), all = [];
      const out = await browser.newContext({ baseURL, ...size, bypassCSP: true, reducedMotion: "reduce", locale: "de-DE" }), visitor = await out.newPage();
      for (const p of open) all.push(...(await look(visitor, await p(ask))));
      await out.close();
      expect(all).toEqual([]);
    });
    test("a short message is as easy to read as the kit made it", async ({ page, baseURL }) => {
      await rita(page, baseURL);
      const ink = (l: Locator) => l.evaluate((e) => getComputedStyle(e).color);
      for (const mode of ["light", "dark"]) {
        await page.addInitScript((mode) => localStorage.setItem("cell.look", JSON.stringify({ mode })), mode);
        await page.goto("/settings");
        await page.getByRole("switch", { name: "Einmal im Jahr in Ruhe reden" }).click();
        const says = page.getByText("Gilt ab jetzt.", { exact: true });
        await expect(says).toBeVisible();
        expect(await ink(says), mode).toBe(await ink(says.locator("..")));
      }
    });
    test("what opens over a page holds together", async ({ page, baseURL }) => {
      const ask = await rita(page, baseURL), all = [];
      for (const [who, item, name] of over)
        all.push(...(await audit(page, { name, path: `/people/${await whoIs(ask, who)}` }, { phone, scope: "[role=dialog]", lang: "de", open: async (p) => (item === "Auf Wunsch löschen" && (await p.getByRole("button", { name: "Mehr", exact: true }).click()), await p.getByRole(item === "Auf Wunsch löschen" ? "menuitem" : "button", { name: item }).click(), await expect(p.getByRole("dialog").getByRole("button").nth(2)).toBeVisible()) })));
      expect(all).toEqual([]);
    });
  });
