// Proofs, briefings and things handed out, done as people do them.
import { expect, test, type Browser, type Page } from "@playwright/test";

const errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ viewport: { width, height: width < 500 ? 844 : 900 } });
  await c.addCookies([{ name: "as", value: who, url: `http://localhost:${process.env.PORT ?? 8099}` }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));

test("a text goes out, a question comes first, and only then the yes", async ({ browser }) => {
  const rita = await as(browser, "rita.sommer");
  await rita.goto("/proofs");
  await rita.getByRole("button", { name: "Etwas zum Lesen geben" }).click();
  await rita.getByRole("button", { name: /Eigener Text/ }).click();
  const sheet = rita.getByRole("dialog");
  await sheet.getByLabel("Titel").fill("Der neue Ofen");
  await sheet.getByLabel("Text", { exact: true }).fill("Er wird um halb vier eingeschaltet. Wer zuerst da ist, macht das.");
  await sheet.getByRole("radio", { name: "Teams" }).click();
  await sheet.getByRole("button", { name: "Backstube" }).click();
  await sheet.getByRole("button", { name: "Zum Lesen geben" }).click();
  await expect(rita.getByRole("button", { name: /^Der neue Ofen/ })).toBeVisible();

  const tom = await as(browser, "tom.brandt", 390);
  await tom.goto("/read");
  await expect(tom.getByRole("heading", { name: "Sicher arbeiten" })).toBeVisible();
  await tom.getByRole("button", { name: "Ja, verstanden" }).click();
  await expect(tom.getByRole("heading", { name: "Hausregeln" })).toBeVisible();
  await tom.getByRole("button", { name: "Gelesen und verstanden" }).click();
  await expect(tom.getByRole("heading", { name: "Der neue Ofen" })).toBeVisible();
  await tom.getByRole("button", { name: "Ich habe eine Frage" }).click();
  await tom.getByLabel("Was ist unklar?").fill("Und am Sonntag?");
  await tom.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(tom.getByRole("heading", { name: "Danke, das war alles" })).toBeVisible();

  const lena = await as(browser, "lena.vogt");
  await lena.goto("/");
  const card = lena.locator("article", { hasText: "Tom hat eine Frage zu: Der neue Ofen" });
  await card.getByRole("button").first().click();
  await expect(card.getByText("Und am Sonntag?")).toBeVisible();
  await card.getByRole("button", { name: "Haben wir geklärt" }).click();
  await expect(card).toHaveCount(0);
  await tom.goto("/read");
  await tom.getByRole("button", { name: "Gelesen und verstanden" }).click();
  await expect(tom.getByRole("heading", { name: "Danke, das war alles" })).toBeVisible();
});

test("a lead holds the briefing, and who was there confirms it", async ({ browser }) => {
  const yusuf = await as(browser, "yusuf.arslan");
  await yusuf.goto("/");
  const card = yusuf.locator("article", { hasText: "Sicher arbeiten: zehn Minuten mit" });
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: "Stichpunkte ansehen" }).click();
  const sheet = yusuf.getByRole("dialog", { name: "Sicher arbeiten" });
  await expect(sheet.getByText("Überfall oder Diebstahl:")).toBeVisible(); // a shop's own point
  await sheet.getByRole("button", { name: "Klara", exact: true }).click(); // not there today
  await sheet.getByRole("button", { name: "Heute mit Ben besprochen" }).click();
  await expect(yusuf.getByText("Alle, die dabei waren, bestätigen es kurz selbst.")).toBeVisible();
  const ben = await as(browser, "ben.krueger", 390);
  await ben.goto("/read");
  await expect(ben.getByText("Warst du dabei, und war alles klar?")).toBeVisible();
});

test("a paper is read, looked at and kept, and nobody is asked any more", async ({ browser }) => {
  const ben = await as(browser, "ben.krueger", 390);
  await ben.goto("/me?proof=hygiene");
  const day = new Date(Date.now() - 20 * 864e5), two = (n: number) => String(n).padStart(2, "0");
  const words = `Gesundheitsamt\nBescheinigung nach dem Infektionsschutzgesetz\nHerr Ben Krüger wurde am ${two(day.getDate())}.${two(day.getMonth() + 1)}.${day.getFullYear()} belehrt.`;
  const sheet = ben.getByRole("dialog");
  await sheet.locator("input[type=file]").setInputFiles({ name: "blatt.txt", mimeType: "text/plain", buffer: Buffer.from(words) });
  await expect(sheet.getByText("Das steht darauf. Stimmt es?")).toBeVisible();
  await expect(sheet.getByLabel("Ausgestellt am")).toHaveValue(`${day.getFullYear()}-${two(day.getMonth() + 1)}-${two(day.getDate())}`);
  await sheet.getByRole("button", { name: "Stimmt so" }).click();
  await expect(ben.getByText("Bescheinigung vom Gesundheitsamt")).toBeVisible();
  await expect(ben.getByRole("link", { name: "Bescheinigung vom Gesundheitsamt öffnen" })).toBeVisible();
  const rita = await as(browser, "rita.sommer");
  await rita.goto("/proofs");
  await expect(rita.getByRole("button", { name: /^Bescheinigung vom Gesundheitsamt/ })).not.toContainText("Ben");
  await rita.getByRole("button", { name: "Liste zum Vorzeigen" }).click();
  await expect(rita.getByText("Nachweise, Bäckerei Krume GmbH")).toBeVisible();
  await rita.setViewportSize({ width: 800, height: 1100 });
  await rita.emulateMedia({ media: "print" }); // on paper the list has the whole width, no column is cut off
  const table = rita.getByRole("table").first();
  expect((await table.boundingBox())!.width).toBeGreaterThan(700);
  expect(await table.evaluate((x) => x.parentElement!.scrollWidth - x.parentElement!.clientWidth)).toBeLessThanOrEqual(0);
});

test("what others with the job have is handed out with one press, and comes back", async ({ browser }) => {
  const lena = await as(browser, "lena.vogt");
  await lena.goto("/people");
  await lena.getByRole("button", { name: /Nele Friedrich/ }).first().click();
  await lena.getByRole("button", { name: "Etwas ausgeben" }).click();
  await lena.getByRole("dialog").getByRole("button", { name: "3 Dinge ausgegeben" }).click();
  await lena.getByRole("button", { name: "Arbeitskleidung ist zurück" }).click();
  await expect(lena.getByRole("button", { name: "Arbeitskleidung ist zurück" })).toHaveCount(0);
  await expect(lena.getByRole("button", { name: "Schlüssel Backstube ist zurück" })).toBeVisible();
});

test("another trade asks for more, and says why", async ({ browser }) => {
  const rita = await as(browser, "rita.sommer", 390);
  await rita.goto("/settings");
  await rita.locator("#trade").getByRole("button", { name: "Ändern" }).click();
  const sheet = rita.getByRole("dialog", { name: "Was macht ihr?" });
  await expect(sheet.getByRole("switch", { name: "Neue vor der ersten Stunde anmelden" })).not.toBeChecked();
  await sheet.getByRole("button", { name: "Café, Restaurant, Hotel" }).click();
  await expect(sheet.getByRole("switch", { name: "Neue vor der ersten Stunde anmelden" })).toBeChecked();
  await sheet.getByRole("button", { name: "Ja, kümmer dich darum" }).click();
  await expect(rita.locator("#trade")).toContainText("Verträge unterschreibt ihr auf Papier");
});
