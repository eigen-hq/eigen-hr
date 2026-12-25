// Every page and sheet in both tones, wide and on a phone: nothing sticks out,
// nothing fails, and everyone can read and reach it.
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test.describe.configure({ mode: "parallel", timeout: 240_000 });
const pages = ["/", "/time", "/time?account=1", "/plan", "/leave", "/leave?calendar=1", "/team", "/people", "/people?view=tree", "/people?list=1", "/people?new=1", "/me", "/proofs", "/proofs?list=1", "/proofs?new=1", "/proofs?add=firstaid", "/read", "/accidents", "/jobs", "/payroll", "/payroll/raise", "/settings", "/join"];

for (const tone of ["dark", "light"] as const)
  for (const width of [1440, 390])
    test(`every page holds together, ${tone}, ${width} px`, async ({ browser, baseURL }) => {
      const context = await browser.newContext({ baseURL, viewport: { width, height: 844 }, colorScheme: tone, locale: tone === "dark" ? "de-DE" : "en-GB", reducedMotion: "reduce" });
      await context.addCookies([{ name: "as", value: "rita.sommer", url: baseURL! }]);
      const page = await context.newPage();
      const wrong: string[] = [];
      page.on("pageerror", (e) => wrong.push(e.message));
      page.on("response", (r) => r.status() >= 400 && wrong.push(`${r.status()} ${r.url()}`));
      await page.addInitScript((mode) => localStorage.setItem("cell.look", JSON.stringify({ mode })), tone);
      const ask = async (op: string, input = {}) => (await page.request.post(`/api/${op}`, { data: input })).json();
      const { people } = await ask("listStaff"), { jobs } = await ask("listJobs");
      const job = jobs.find((j: { state: string }) => j.state === "open"), { applicants } = await ask("listApplicants", { job: job.id });
      const mia = people.find((p: { name: string }) => p.name === "Mia Novak");
      const clock = await ask("openClock", { name: `${tone} ${width}` }), wall = new URL((await ask("newClockLink", { id: clock.id })).url).pathname;
      // Pay and papers: the month's payslips, one of them, a letter to confirm and one that is out.
      const month = new Date(new Date().getFullYear(), new Date().getMonth() - 1, 15).toISOString().slice(0, 7), { slips } = await ask("getPayslips", { month });
      const { confirmations } = await ask("listConfirmations", { person: people.find((p: { name: string }) => p.name === "Sofia Marino").id });
      const { papers } = await ask("getPerson", { person: people.find((p: { name: string }) => p.name === "Tom Brandt").id });
      const { accidents } = await ask("listAccidents", { all: true });
      const mine = [`/accidents/${accidents[0].id}`, `/payroll/${month}`, `/payslips/${slips[0].id}`, `/confirmations/${confirmations[0].id}`, `/papers/${papers.find((p: { kind: string }) => p.kind === "certificate").id}`];
      const { url } = await ask("getInterviewLink", { id: applicants[0].id }), dates = [new URL(url).pathname, `/applicants/${applicants[0].id}?meet=1`];
      // A talk she asked for, and the last one of a year.
      const ritas = people.find((p: { name: string }) => p.name === "Rita Sommer"), talks = () => ask("getOneOnOnes", { person: ritas.id });
      if (!(await talks()).now.length) await ask("askForOneOnOne", { with: (await talks()).ask[0].id });
      const { now, before } = await talks();
      mine.push(`/oneonone/${now[0].id}`, `/oneonone/${before[0].id}`);
      for (const path of [...pages, ...dates, `/settings?clock=${clock.id}`, wall, `/people/${mia.id}`, `/jobs/${job.id}`, `/applicants/${applicants[0].id}`, `/join/${job.slug}`, ...mine]) {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
        await page.waitForLoadState("networkidle");
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${path} is wider than the screen`).toBeLessThanOrEqual(0);
        const found = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
        for (const v of found.violations) wrong.push(`${path} ${v.id}: ${v.nodes.map((n) => `${n.target} ${n.any[0]?.message ?? ""}`).slice(0, 3).join(" | ")}`);
      }
      expect(wrong).toEqual([]);
      await context.close();
    });
