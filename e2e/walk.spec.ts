// What people do here most, done as they do it. The example is made anew for
// every run and lies around today, so no test names a date.
import { expect, test, type Browser, type Page } from "@playwright/test";

const errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ viewport: { width, height: width < 500 ? 844 : 900 } });
  await c.addCookies([{ name: "as", value: who, url: "http://localhost:8099" }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && errors.push(m.text()));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));

test("leave that is in nobody's way is settled at once", async ({ browser }) => {
  const p = await as(browser, "sofia.marino");
  await p.goto("/leave");
  await p.getByRole("button", { name: "Frei nehmen", exact: true }).click();
  const sheet = p.getByRole("dialog");
  // Two months on, nobody has plans yet.
  for (let i = 0; i < 4; i++) await sheet.getByRole("button", { name: "Nächster Monat" }).click();
  await sheet.getByRole("group", { name: "Tage" }).getByText("12", { exact: true }).click();
  await sheet.getByRole("group", { name: "Tage" }).getByText("18", { exact: true }).click();
  await expect(sheet.getByText("Passt für alle.")).toBeVisible();
  await sheet.getByRole("button", { name: "Urlaub nehmen" }).click();
  await expect(p.getByText("Steht. Schöne freie Tage!")).toBeVisible();
  await expect(sheet).toHaveCount(0);
});

test("a wish in the way comes with other days, for the lead to suggest", async ({ browser }) => {
  const p = await as(browser, "lena.vogt");
  await p.goto("/");
  const card = p.locator("article", { hasText: "Tom möchte" });
  await expect(card.getByText("ist schon Mia, Oskar und Ali weg").or(card.getByText("weg. Dann wäre zu wenig vom Team da"))).toBeVisible();
  await card.getByRole("button", { name: "Andere Tage vorschlagen" }).click();
  await expect(p.getByText("Gesagt. Die Antwort ist unterwegs.")).toBeVisible();
  await expect(p.locator("article", { hasText: "Tom möchte" })).toHaveCount(0);
  const t = await as(browser, "tom.brandt");
  await t.goto("/leave");
  await expect(t.getByText("würde es gehen, magst du das nehmen?")).toBeVisible();
});

test("a day is right with one press, or changed and booked on a project", async ({ browser }) => {
  const p = await as(browser, "mia.novak");
  await p.goto("/time");
  await p.getByRole("button", { name: "Stimmt so" }).or(p.getByRole("link", { name: "Ansehen" })).first().waitFor();
  if (!(await p.getByRole("button", { name: "Stimmt so" }).isVisible())) await p.getByRole("link", { name: "Ansehen" }).click();
  await p.getByRole("button", { name: "Stimmt so" }).click();
  await expect(p.getByText("Danke, die Tage zählen.")).toBeVisible();
  await p.getByRole("link", { name: "Woche davor" }).click();
  await p.locator("ol.week button.day").first().click();
  const sheet = p.getByRole("dialog");
  await sheet.getByRole("button", { name: "Zeit auf ein Projekt buchen" }).click();
  await sheet.getByRole("combobox").first().selectOption({ label: "Neue Rezepte" });
  await sheet.getByRole("button", { name: "So war es" }).click();
  await expect(sheet).toHaveCount(0);
  await expect(p.getByText("Neue Rezepte").first()).toBeVisible();
});

test("ill in two presses on a phone, and back again", async ({ browser }) => {
  const p = await as(browser, "ali.demir", 390);
  await p.goto("/");
  await p.getByRole("button", { name: "Ich bin krank" }).click();
  await p.getByRole("dialog").getByRole("button", { name: "Krank melden" }).click();
  await expect(p.getByRole("heading", { name: /Gute Besserung/ })).toBeVisible();
  await p.getByRole("button", { name: "Ich bin wieder da" }).click();
  await expect(p.getByText("Schön, dass du wieder da bist.")).toBeVisible();
});

test("someone new: a file, a contract to send, the payroll office told", async ({ browser }) => {
  const p = await as(browser, "rita.sommer", 390);
  await p.goto("/people?new=1");
  const sheet = p.getByRole("dialog");
  await sheet.getByLabel("Name").fill("Emil Sander");
  await sheet.getByLabel("Aufgabe").fill("Bäcker");
  await sheet.getByLabel("Team").fill("Backstube");
  await sheet.getByLabel("Stunden in der Woche").fill("38,5");
  await sheet.getByLabel("Gehalt im Monat").fill("3.050");
  await sheet.getByLabel(/Private Mailadresse/).fill("emil@post.example");
  await sheet.getByRole("button", { name: "Einstellen" }).click();
  await expect(p.getByRole("heading", { name: "Emil Sander" })).toBeVisible();
  await p.getByRole("button", { name: "Dem Lohnbüro schicken" }).click();
  await expect(p.getByText("Die Mail ans Lohnbüro ist unterwegs.")).toBeVisible();
  await p.getByRole("button", { name: "Entwurf ansehen" }).click();
  await expect(p.getByText("3.050,00 Euro brutto im Monat")).toBeVisible();
  await expect(p.getByText("38,5 Stunden")).toBeVisible();
});

test("an application comes in from outside and gets an answer", async ({ browser }) => {
  const out = await (await browser.newContext()).newPage();
  await out.goto("/join/baecker");
  await out.getByLabel("Dein Name").fill("Mara Lenz");
  await out.getByLabel("Deine Mailadresse").fill("mara@post.example");
  await out.getByLabel(/Warum du/).fill("Ich habe sechs Jahre in einer Backstube gearbeitet und fange gern um vier Uhr an.");
  await out.getByRole("button", { name: "Abschicken" }).click();
  await expect(out.getByText("Danke, das ist angekommen")).toBeVisible();
  const p = await as(browser, "rita.sommer");
  await p.goto("/jobs");
  await p.getByRole("link", { name: /Bäcker/ }).click();
  await p.getByRole("link", { name: /Mara Lenz/ }).click();
  await expect(p.getByText("Ich zitiere nur, was dasteht.")).toBeVisible();
  await p.getByRole("button", { name: "Absagen" }).click();
  await p.getByRole("dialog").getByRole("button", { name: "Senden" }).click();
  await expect(p.getByText(/Alles darüber wird am .* gelöscht/)).toBeVisible();
});

test("the month goes to the payroll office, and opens again", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/payroll");
  await p.getByRole("button", { name: "Übergeben" }).click();
  await p.getByRole("dialog").getByRole("button", { name: "Schicken und schließen" }).click();
  await expect(p.getByRole("heading", { name: /ist übergeben/ })).toBeVisible();
  await p.getByRole("button", { name: "Wieder öffnen" }).click();
  await expect(p.getByRole("button", { name: "Übergeben" })).toBeVisible();
});

test("a whole list of staff goes in at once", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/people");
  await p.getByRole("button", { name: "Liste hochladen" }).click();
  await p.getByRole("dialog").locator("input[type=file]").setInputFiles({ name: "liste.csv", mimeType: "text/csv", buffer: Buffer.from("Name;Eintritt;Wochenstunden;Resturlaub\nPia Pfau;01.04.2020;40;6\nKai Kranich;;40;\nTom Brandt;01.01.2022;40;\n") });
  await expect(p.getByRole("dialog", { name: "2 Menschen gefunden" })).toBeVisible();
  await expect(p.getByText("Tom Brandt hat schon eine Akte")).toBeVisible();
  // The way on leads to what is missing, and then in.
  await p.getByRole("button", { name: "Zeig mir, was fehlt" }).click();
  await expect(p.getByLabel("Erster Tag")).toBeFocused();
  await p.getByLabel("Erster Tag").fill("2021-02-01");
  await p.getByRole("button", { name: "Alle 2 eintragen" }).click();
  await p.getByRole("button", { name: "Resturlaub eintragen" }).click();
  await p.getByLabel("Resturlaub von Kai Kranich").fill("3,5");
  await p.getByRole("dialog").getByRole("button", { name: "Eintragen" }).click();
  await p.getByRole("button", { name: /Kai Kranich/ }).click();
  await expect(p.getByText("3,5 Tage übrig")).toBeVisible();
});

test("nobody opens what is not theirs", async ({ browser }) => {
  const p = await as(browser, "tom.brandt");
  for (const path of ["/payroll", "/settings", "/people"]) {
    await p.goto(path);
    await expect(p.locator("main")).not.toContainText(/€|Bankverbindung DE/);
  }
  await p.goto("/people");
  await expect(p.getByRole("link", { name: "Lohn" })).toHaveCount(0);
});

test("every page fits a phone, in both languages", async ({ browser }) => {
  for (const lang of ["de", "en"]) {
    const p = await as(browser, "rita.sommer", 390);
    await p.addInitScript((l) => localStorage.setItem("app.lang", l), lang);
    for (const path of ["/", "/time", "/leave", "/team", "/people", "/people?view=tree", "/me", "/jobs", "/payroll", "/settings"]) {
      await p.goto(path);
      await expect(p.locator("main h1")).toBeVisible();
      expect(await p.evaluate(() => document.documentElement.scrollWidth - innerWidth), path).toBeLessThanOrEqual(0);
    }
  }
});
