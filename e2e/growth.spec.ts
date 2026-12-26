// The talk once a year and paid days for a course, each walked by both sides.
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { expect, test } from "./as";

const ask = async (p: Page, op: string, data = {}) => p.request.post(`/api/${op}`, { data });
const idOf = async (p: Page, name: string) => (await (await ask(p, "listStaff")).json()).people.find((x: { name: string }) => x.name === name).id as string;
/** A step on the start page, opened when it waits as a line. */
async function step(p: Page, title: RegExp | string) {
  const card = p.locator("article", { hasText: title });
  const more = p.getByRole("button", { name: /weitere zeigen/ });
  await card.or(more).first().waitFor();
  if (!(await card.isVisible())) await more.click();
  if (!(await card.locator(".b.p").isVisible())) await card.getByRole("button").first().click();
  return card;
}

test("once a year two people talk, and only what both say yes to counts", async ({ as }) => {
  const jonas = await as("jonas.reuter");
  await jonas.goto("/");
  await (await step(jonas, "Zeit für ein Gespräch mit Carla")).getByRole("button", { name: "Tag vorschlagen" }).click();
  await expect(jonas.getByText(/Carla weiß Bescheid\. Ihr sprecht am/)).toBeVisible();

  // Carla thinks about it, for herself first.
  const carla = await as("carla.weiss", 390);
  await carla.goto("/me");
  await carla.getByRole("link", { name: /Gespräch mit Jonas/ }).click();
  await expect(carla.getByText("Carla fragt bei drei Brautpaaren nach")).toBeVisible();
  await carla.getByLabel("Was läuft gut?").fill("Die Torten machen mir Freude.");
  await expect(carla.getByText("Gemerkt")).toBeVisible();
  await expect(carla.getByText("Das liest nur du.")).toBeVisible();
  const path = new URL(carla.url()).pathname;
  await jonas.goto(path);
  await expect(jonas.getByText("Das wisst ihr beide")).toBeVisible();
  await expect(jonas.getByText("Die Torten machen mir Freude.")).toHaveCount(0);
  await carla.getByRole("switch", { name: "Jonas darf es vorher lesen" }).click();
  await expect(jonas.getByText("Die Torten machen mir Freude.")).toBeVisible(); // without loading the page
  const found = await new AxeBuilder({ page: carla }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
  expect(found.violations.map((v) => `${v.id} ${v.nodes[0]?.target}`)).toEqual([]);

  // Afterwards it is told in a few sentences and comes back as points.
  await jonas.getByRole("button", { name: "Mehr" }).click();
  await jonas.getByRole("menuitem", { name: "Wir haben schon gesprochen" }).click();
  await jonas.getByLabel("Was ihr vereinbart habt").fill("Carla zeigt Hana die Zuckerblumen. Die Firma zahlt den Kurs für Torten. Es war ein schönes Gespräch.");
  await jonas.getByRole("button", { name: "Punkte daraus machen" }).click();
  await expect(jonas.getByLabel("Punkt 1")).toHaveValue("Carla zeigt Hana die Zuckerblumen");
  await expect(jonas.getByRole("radiogroup", { name: "Wer macht es?" }).nth(1).getByRole("radio", { name: "Firma" })).toBeChecked();
  await expect(jonas.getByText("„Es war ein schönes Gespräch.“")).toBeVisible(); // left out, and it says so
  await jonas.getByRole("button", { name: "Carla zu lesen geben" }).click();
  await expect(jonas.getByRole("heading", { name: "Jetzt ist Carla dran" })).toBeVisible();

  await carla.goto("/");
  await (await step(carla, "Jonas hat aufgeschrieben")).getByRole("button", { name: "Lesen" }).click();
  await carla.getByRole("button", { name: "Passt so" }).click();
  await expect(carla.getByRole("heading", { name: "Das habt ihr vereinbart" })).toBeVisible();
  await carla.getByRole("button", { name: "Carla zeigt Hana die Zuckerblumen: erledigt" }).click();
  await expect(carla.getByText(/erledigt am/)).toBeVisible();

  // Who looks after people sees that it was, and what the company is asked for.
  const rita = await as("rita.sommer");
  await rita.goto(`/people/${await idOf(rita, "Carla Weiß")}`);
  await expect(rita.getByText("Die Firma zahlt den Kurs für Torten")).toBeVisible();
  await expect(rita.getByText("Zuckerblumen")).toHaveCount(0);
  await rita.goto(path);
  await expect(rita.getByRole("link", { name: "Zu meiner Akte" })).toBeVisible(); // there is nothing here for her
  expect((await ask(rita, "getOneOnOne", { id: path.split("/").pop() })).status()).toBe(404);
});

test("anybody can ask for a talk, and nobody else learns of it", async ({ as }) => {
  const tom = await as("tom.brandt", 390);
  await tom.goto("/me");
  await tom.getByRole("button", { name: "Ich möchte mit Lena sprechen" }).click();
  await expect(tom.getByText("Lena weiß Bescheid und schlägt dir einen Tag vor.")).toBeVisible();

  const lena = await as("lena.vogt", 390);
  await lena.goto("/");
  await (await step(lena, "Tom möchte mit dir sprechen")).getByRole("button", { name: "Tag vorschlagen" }).click();
  await expect(lena.getByText(/^Ihr sprecht am/)).toBeVisible();
  await expect(tom.getByRole("link", { name: /Gespräch mit Lena/ })).toContainText(/tag, \d+\./); // the day is there by itself

  const rita = await as("rita.sommer");
  const tomsID = await idOf(rita, "Tom Brandt");
  expect((await (await ask(rita, "getOneOnOnes", { person: tomsID })).json()).now).toEqual([]);

  // The other way round: Lena names a day, an hour and what it is about, and it is not the yearly one.
  await lena.goto(`/people/${await idOf(lena, "Mia Novak")}`);
  await lena.getByRole("button", { name: "Mit Mia sprechen" }).click();
  await lena.getByLabel("An welchem Tag?").fill(new Date(Date.now() + 9 * 864e5).toISOString().slice(0, 10));
  await lena.getByLabel("Um wie viel Uhr?").fill("14:00");
  await lena.getByLabel("Worum geht es?").fill("Dein Lehrgang im Frühjahr");
  await lena.getByRole("button", { name: "Mia den Tag vorschlagen" }).click();
  await lena.getByRole("link", { name: /Gespräch mit Mia/ }).click();
  await expect(lena.getByRole("heading", { name: /um 14:00 Uhr/ })).toBeVisible();
  await expect(lena.getByText("Dein Lehrgang im Frühjahr")).toBeVisible();
  await expect(lena.getByText("Drei Fragen zum Nachdenken")).toHaveCount(0);
});

test("a course costs no leave: a photo, the law's day for an answer, and a yes", async ({ as }) => {
  const tom = await as("tom.brandt", 390);
  // The first Tuesday, Wednesday or Thursday far enough ahead that is no holiday.
  const day = (n: number) => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);
  const { holidays } = await (await ask(tom, "listAway", { from: day(63), to: day(80) })).json();
  const on = [...Array(17).keys()].map((n) => day(63 + n)).find((d) => [2, 3, 4].includes(new Date(d).getUTCDay()) && !holidays.some((h: { day: string }) => h.day === d))!;
  await tom.goto("/leave");
  await tom.getByRole("button", { name: "Frei nehmen" }).first().click();
  const sheet = tom.getByRole("dialog");
  await tom.route("**/api/readProof", async (r) => (await new Promise((go) => setTimeout(go, 1500)), r.continue()));
  await sheet.getByRole("radio", { name: "Anderes" }).click();
  await sheet.getByLabel("Was ist der Anlass?").first().selectOption("education");
  const date = sheet.locator(`button[data-d="${on}"]`);
  for (let i = 1; i < 5 && !(await date.isVisible()); i++) await sheet.getByRole("group", { name: "Monat" }).getByRole("button").nth(i).click();
  await date.click();
  await expect(sheet.getByText("kein Tag Urlaub weg")).toBeVisible();
  await expect(sheet.getByText(/Es fehlt nur noch die Anerkennung/)).toBeVisible();
  const reads = tom.waitForRequest("**/api/readProof"), read = tom.waitForResponse("**/api/readProof");
  await sheet.locator("input[type=file]").setInputFiles({ name: "anerkennung.png", mimeType: "image/png", buffer: await tom.screenshot() });
  // Typed while the photo is still being read: what is typed stays.
  await reads;
  await sheet.getByLabel("Wie heißt der Kurs?").fill("Sauerteig für Fortgeschrittene");
  await expect(sheet.getByText(/Kommt bis dahin nichts, gilt es als Ja/)).toBeVisible();
  await read;
  await expect(sheet.getByLabel("Wie heißt der Kurs?")).toHaveValue("Sauerteig für Fortgeschrittene");
  await sheet.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(tom.getByText("Gefragt. Ich melde mich")).toBeVisible();

  const lena = await as("lena.vogt");
  await lena.goto("/");
  const card = await step(lena, /Tom .*Bildungszeit/);
  await expect(card.getByText(/Darauf hat Tom ein Recht/)).toBeVisible();
  await card.getByRole("button", { name: "Zusagen" }).click();
  await expect(card).toHaveCount(0);
  await tom.goto("/me");
  await expect(tom.getByRole("link", { name: "Kurs: Sauerteig für Fortgeschrittene" })).toBeVisible();
});
