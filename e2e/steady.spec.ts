// Who types looks at the field, not at what it does to the rest of the form.
// So nothing moves while they do: what typing brings has its place already.
import { day, expect, test } from "./as";
import type { Page } from "@playwright/test";

type Open = (p: Page) => Promise<void>;
const card = (p: Page, says: string | RegExp) => p.locator("section").filter({ hasText: says }).last();
const head = (p: Page, says: string) => p.locator("h2, h3").filter({ hasText: says }).getByRole("button", { name: "Ändern", exact: true });
const press = (name: string | RegExp): Open => (p) => p.getByRole("button", { name }).first().click();
const mia = async (p: Page) => {
  await p.goto("/people");
  await p.getByRole("main").getByText("Mia Novak").first().click();
  await p.getByRole("heading", { level: 1, name: "Mia Novak" }).waitFor();
};
const at = (path: string, open: Open): Open => async (p) => {
  await p.goto(path);
  await open(p);
};
const of = (open: Open): Open => async (p) => {
  await mia(p);
  await open(p);
};

const sheets: [name: string, who: string, open: Open][] = [
  ["Einmal dazu", "rita.sommer", at("/payroll", (p) => card(p, "Einmal dazu").getByRole("button", { name: "Eintragen" }).click())],
  ["Vereinbart", "rita.sommer", of((p) => head(p, "Das ist vereinbart").click())],
  ["Verlässt uns", "rita.sommer", of(press("Verlässt uns"))],
  ["Angaben", "rita.sommer", of((p) => head(p, "Angaben").click())],
  ["Für den Lohn", "rita.sommer", of((p) => head(p, "Für den Lohn").click())],
  ["Freie Tage", "rita.sommer", of(press("Freie Tage"))],
  ["Krank melden", "rita.sommer", of(press("Krank melden"))],
  ["Neue Stelle", "rita.sommer", at("/jobs", press("Neue Stelle"))],
  ["Einstellen", "rita.sommer", at("/people?hire=1", async () => {})],
  ["Zeitkonto", "rita.sommer", of(async (p) => {
    await p.getByRole("link", { name: "Zeitkonto ansehen" }).click();
    await press("Richtigstellen")(p);
  })],
  ["Betriebsferien", "rita.sommer", at("/team", press("Noch welche eintragen"))],
  ["Neues Projekt", "rita.sommer", at("/time", press("Neues Projekt"))],
  ["Schicht dazu", "lena.vogt", at("/plan", press("Schicht dazu"))],
  ["Feste Zeiten", "ben.krueger", at("/plan", press("Zeiten sagen"))],
  ["Ein Tag", "ben.krueger", at("/time", async (p) => {
    await p.getByRole("link", { name: "Woche davor" }).click();
    await p.locator("ol.week button.day").first().click();
  })],
];

/** Where every field and every button of the open sheet stands, whatever is scrolled. */
const places = (p: Page) =>
  p.getByRole("dialog").evaluate((d) => {
    const out: Record<string, number[]> = {};
    for (const e of d.querySelectorAll<HTMLElement>("input, select, textarea, button, summary")) {
      if (!e.offsetParent || e.closest('[aria-label="Monat"]')) continue; // the row of months goes to the one that was said, and is to
      const r = e.getBoundingClientRect();
      let down = 0;
      for (let x = e.parentElement; x && x !== d.parentElement; x = x.parentElement) down += x.scrollTop;
      let name = (e.closest("label")?.textContent || e.getAttribute("aria-label") || e.textContent || "").trim().slice(0, 40);
      while (out[name]) name += "+";
      out[name] = [Math.round(r.left), Math.round(r.top + down)];
    }
    return out;
  });

const words: Record<string, string> = { number: "31", date: day(60) /* on a day that is over the form asks for more */, time: "09:10", text: "Gartenstraße 5, eine Woche im März", textarea: "Weil es so vereinbart ist", tel: "030 1234567", email: "m@example.org" };

for (const width of [1280, 390])
  test(`nothing moves while somebody types, ${width} wide`, async ({ as }) => {
    test.setTimeout(120_000);
    const moved: string[] = [];
    const look = async ([name, who, open]: (typeof sheets)[number]) => {
      const p = await as(who, width);
      p.setDefaultTimeout(8000);
      const d = p.getByRole("dialog");
      try {
        await open(p);
        await d.waitFor();
      } catch (e) {
        moved.push(`${name}: ${String(e).slice(0, 200)}`);
        return;
      }
      await p.waitForTimeout(500);
      // A button that names a form another part of the page has the id of does nothing, and says nothing.
      if (await d.locator("button[form]").evaluateAll((l) => l.some((b) => !(b as HTMLButtonElement).form))) moved.push(`${name}: the button belongs to no form`);
      const fields = d.locator("input:not([type=checkbox]):not([type=radio]):not([type=file]), textarea");
      for (let i = 0; i < (await fields.count()); i++) {
        const f = fields.nth(i);
        if (!(await f.isVisible()) || !(await f.isEnabled())) continue;
        const kind = await f.evaluate((e) => (e.tagName === "TEXTAREA" ? "textarea" : (e as HTMLInputElement).type));
        await f.scrollIntoViewIfNeeded();
        await f.focus();
        const label = await f.evaluate((e) => (e.closest("label")?.textContent || e.getAttribute("aria-label") || "").trim().slice(0, 40));
        const before = await places(p);
        // The sentence a form begins with gets the example that stands in it, and the form understands it.
        const example = await f.evaluate((e) => (e.closest(".say") ? (e as HTMLTextAreaElement).placeholder : ""));
        await f.fill(example || (/^(Gehalt|Lohn)/.test(label) ? "3300" : words[kind] ?? words.text!)).catch(() => {});
        await p.waitForTimeout(example ? 900 : 450);
        if (example && !(await d.locator(".say p").innerText()).match(/verstanden|gelesen/)) moved.push(`${name}: does not understand its own example „${example}“`);
        if (process.env.SHOW && example) await p.screenshot({ path: `${process.env.SHOW}/${width}-${name.replaceAll(" ", "-")}.png` });
        const after = await places(p);
        if (example && name === "Ein Tag") continue; // as many lines as the day had parts
        const gone = Object.keys(before).filter((k) => after[k] && (Math.abs(after[k]![0]! - before[k]![0]!) > 1 || Math.abs(after[k]![1]! - before[k]![1]!) > 1));
        if (gone.length) moved.push(`${name}, „${label}“: ${gone.slice(0, 2).map((k) => `${k} ${before[k]} → ${after[k] ?? "weg"}`).join("; ")} (${gone.length})`);
      }
      await p.context().close();
    };
    // They only look, so several go side by side.
    for (let i = 0; i < sheets.length; i += 5) await Promise.all(sheets.slice(i, i + 5).map(look));
    expect(moved).toEqual([]);
  });
