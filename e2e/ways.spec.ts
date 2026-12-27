// What people come for most often, done by hand: how many steps it takes from
// the start page, and that it is really done then. A press is a step, and so
// is a field one fills in. A way that grows longer than here is a bug.
import { expect, test } from "./as";
import type { Locator, Page } from "@playwright/test";

class Way {
  steps = 0;
  constructor(readonly p: Page) {}
  get sheet() {
    return this.p.getByRole("dialog");
  }
  press = async (l: Locator) => (this.steps++, l.click());
  say = async (words: string) => (this.steps++, this.sheet.getByRole("textbox").first().fill(words));
  /** The one filled button of the sheet, once it says what comes. */
  yes = async (name: string | RegExp) => {
    await this.press(this.sheet.getByRole("button", { name }));
    await expect(this.sheet).toHaveCount(0);
  };
  menu = (name: RegExp) => this.press(this.p.getByRole("navigation").getByRole("link", { name }).first());
  file = async (name: string) => {
    await this.menu(/^Menschen/);
    await this.press(this.p.getByRole("main").getByText(name).first());
    await this.p.getByRole("heading", { level: 1, name }).waitFor();
  };
  change = (part: string) => this.press(this.p.locator("h2, h3").filter({ hasText: part }).getByRole("button", { name: "Ändern", exact: true }));
}
const button = (w: Way, name: string | RegExp) => w.p.getByRole("button", { name }).first();
const card = (w: Way, says: string) => w.p.locator("section").filter({ hasText: says }).last();
const rita = "rita.sommer", ben = "ben.krueger";

const ways: [name: string, who: string, most: number, go: (w: Way) => Promise<void>][] = [
  ["a bonus", rita, 4, async (w) => {
    await w.menu(/^Lohn/);
    await w.press(card(w, "Einmal dazu").getByRole("button", { name: "Eintragen" }));
    await w.say("Tom bekommt 500 Euro Prämie für die Messe");
    await expect(w.sheet.getByText("Tom bekommt 500 € brutto")).toBeVisible();
    await w.yes(/^Zum Lohn für/);
    await expect(card(w, "Einmal dazu")).toContainText("Prämie für die Messe");
  }],
  ["other hours and other pay", rita, 5, async (w) => {
    await w.file("Tom Brandt");
    await w.change("Das ist vereinbart");
    await w.say("Ab März 30 Stunden an vier Tagen, 2.600 Euro");
    // Fewer days of work, as many weeks off: the leave follows.
    await expect(w.sheet.getByText(/^Ab dem 1\. März.*2\.600 Euro.*30 Stunden statt 40.*Montag bis Donnerstag statt Montag bis Freitag.*22,5 Tage Urlaub/)).toBeVisible();
    await w.press(w.sheet.getByRole("button", { name: "Eintragen und Schreiben ansehen" }));
    await expect(w.p).toHaveURL(/\/papers\//);
  }],
  ["the hours account put right", rita, 6, async (w) => {
    await w.file("Tom Brandt");
    await w.press(w.p.getByRole("link", { name: "Zeitkonto ansehen" }));
    await w.press(button(w, "Richtigstellen"));
    await w.say("gestern 3,5 Stunden dazu, die Inventur hat gefehlt");
    await expect(w.sheet.getByLabel("Stunden")).toHaveValue("3,5");
    await w.press(w.sheet.getByRole("button", { name: "Aufs Konto eintragen" }));
    await expect(w.sheet.getByText("Inventur hat gefehlt")).toBeVisible();
  }],
  ["somebody moves", rita, 5, async (w) => {
    await w.file("Tom Brandt");
    await w.change("Angaben");
    await w.say("zieht am 1. März in die Gartenstraße 5, 10115 Berlin");
    await expect(w.sheet.getByLabel("Straße und Hausnummer")).toHaveValue("Gartenstraße 5");
    await expect(w.sheet.getByLabel("Postleitzahl und Ort")).toHaveValue("10115 Berlin");
    await w.yes("Neue Angaben eintragen");
  }],
  ["one's own new insurance", ben, 5, async (w) => {
    await w.menu(/^Menschen/);
    await w.press(w.p.getByRole("link", { name: "Meine Akte" }));
    await w.change("Für den Lohn");
    await w.say("ab dem nächsten Ersten bei der Barmer");
    await expect(w.sheet.getByLabel("Krankenkasse", { exact: true })).toHaveValue("Barmer");
    await w.yes("Neue Angaben eintragen");
  }],
  ["somebody is ill", rita, 4, async (w) => {
    await w.file("Sofia Marino");
    await w.press(button(w, "Krank melden"));
    await w.press(w.sheet.getByRole("button", { name: "Eintragen" }));
    await expect(w.sheet.getByText(/^Eingetragen/)).toBeVisible(); // it counts; until when may follow
  }],
  ["days off for somebody", rita, 5, async (w) => {
    await w.file("Oskar Lind");
    await w.press(button(w, "Freie Tage"));
    await w.say("eine Woche im Mai");
    await w.p.waitForTimeout(900);
    await w.press(w.sheet.locator(".foot .p"));
    await expect(w.sheet).toHaveCount(0);
  }],
  ["somebody leaves", rita, 5, async (w) => {
    await w.file("Yusuf Arslan");
    await w.press(button(w, "Verlässt uns"));
    await w.say("Aufhebungsvertrag zum 31. März");
    await expect(w.sheet.getByText(/Der letzte Tag ist der 31\. März/)).toBeVisible();
    await w.yes("Eintragen und alles planen");
  }],
  ["the company closes", rita, 5, async (w) => {
    await w.menu(/^Urlaub/);
    await w.press(w.p.getByRole("link", { name: "Wer ist da" }));
    await w.press(button(w, "Noch welche eintragen"));
    await w.say("Betriebsferien vom 3. bis 14. August");
    await expect(w.sheet.getByText(/haben frei|hat frei/)).toBeVisible();
    await w.yes("Eintragen und allen schreiben");
  }],
  ["one more shift", "lena.vogt", 4, async (w) => {
    await w.press(w.p.getByRole("link", { name: /^(Zum Plan|Schichten planen)/ }).first());
    await w.press(button(w, "Schicht dazu"));
    await w.say("Sonntag 8 bis 12 Uhr"); // the one day of the week that is never over
    await expect(w.sheet.getByLabel("Bis")).toHaveValue("12:00");
    await w.yes("In den Plan");
  }],
  ["a day that was different", ben, 5, async (w) => {
    await w.menu(/^(Zeit|Arbeitszeit)/);
    await w.press(w.p.getByRole("link", { name: "Woche davor" }));
    await w.press(w.p.locator("ol.week button.day").first());
    await w.say("8 bis 17 Uhr mit 45 Minuten Pause, davon 3 Stunden für Neue Rezepte");
    await expect(w.sheet.getByLabel("Projekt").first()).toHaveValue(/./);
    await expect(w.sheet.getByLabel("Wie lange").first()).toHaveValue("03:00");
    await w.yes("Tag so eintragen");
  }],
  ["when it never works", ben, 4, async (w) => {
    await w.press(w.p.getByRole("link", { name: "Zum Plan" }).first());
    await w.press(button(w, "Zeiten sagen"));
    await w.say("freitags ab 14 Uhr nicht");
    await expect(w.sheet.getByLabel("Freitag ab")).toHaveValue("14:00");
    await w.yes("Für die Pläne merken");
  }],
  ["a new job", rita, 4, async (w) => {
    await w.menu(/^Bewerb/);
    await w.press(button(w, "Neue Stelle"));
    await w.say("Bäcker für die Frühschicht, 40 Stunden, ab März");
    await w.press(w.sheet.getByRole("button", { name: "Anzeige schreiben" }));
  }],
];

test("what is needed often takes few steps", async ({ as }) => {
  test.setTimeout(150_000);
  const wrong: string[] = [];
  for (const [name, who, most, go] of ways) {
    const p = await as(who);
    p.setDefaultTimeout(6000);
    const w = new Way(p);
    try {
      await p.goto("/");
      await p.getByRole("heading", { level: 1 }).waitFor();
      await go(w);
      if (w.steps > most) wrong.push(`${name}: ${w.steps} steps, at most ${most}`);
    } catch (e) {
      if (process.env.SHOW) await p.screenshot({ path: `${process.env.SHOW}/${name.replaceAll(" ", "-")}.png` });
      wrong.push(`${name}, after ${w.steps} steps: ${String(e).slice(0, 600)}`);
    }
    await p.context().close();
  }
  expect(wrong).toEqual([]);
});

// What a sentence filled in belongs to whoever types: what they put in with their own hands stays, and what is left
// out is asked for, never made up.
test("a sentence fills in, a hand has the last word", async ({ as }) => {
  const p = await as(rita);
  await p.goto("/payroll");
  await p.locator("section").filter({ hasText: "Einmal dazu" }).last().getByRole("button", { name: "Eintragen" }).click();
  const d = p.getByRole("dialog"), words = d.getByRole("textbox").first();
  await words.fill("500 Euro Prämie");
  await expect(d.getByLabel("Betrag, brutto")).toHaveValue("500");
  await expect(d.getByLabel("Für wen?")).toHaveValue("");
  await d.getByLabel("Betrag, brutto").fill("650");
  await words.fill("Tom 500 Euro Prämie für die Messe");
  await expect(d.getByLabel("Für wen?")).toHaveValue(/./);
  await expect(d.getByLabel("Betrag, brutto")).toHaveValue("650");
  await words.fill("");
  await expect(d.getByLabel("Für wen?")).toHaveValue("");
  await expect(d.getByLabel("Betrag, brutto")).toHaveValue("650");
  await d.getByRole("button", { name: /^Zum Lohn für/ }).click();
  await expect(d).toBeVisible(); // nobody said for whom
  // A deduction keeps its sign.
  await d.getByLabel("Betrag, brutto").fill("");
  await words.fill("Tom 40 Euro Abzug für die Kaffeekasse");
  await d.getByLabel("Betrag, brutto").fill("-40");
  await expect(d.getByText("Tom bekommt 40 € brutto weniger")).toBeVisible();
  await d.getByRole("button", { name: /^Zum Lohn für/ }).click();
  await expect(d).toHaveCount(0);
});
