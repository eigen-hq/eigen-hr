// Pay and papers, done as people do it: what the payroll office sends finds
// its way to everyone.
import { expect, test, type Browser, type Page } from "@playwright/test";

const at = `http://localhost:${process.env.PORT ?? 8099}`, errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ viewport: { width, height: width < 500 ? 844 : 900 } });
  await c.addCookies([{ name: "as", value: who, url: at }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && errors.push(m.text()));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));

/** A PDF as a payroll office makes one. */
async function pdf(browser: Browser, html: string): Promise<Buffer> {
  const p = await (await browser.newContext()).newPage();
  await p.setContent(html);
  const b = await p.pdf({ format: "A4" });
  await p.context().close();
  return b;
}

test("payslips come back, one is wrong, and everyone finds theirs", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/");
  const card = p.locator("article", { hasText: "13 von 14 Abrechnungen" });
  await card.getByRole("button", { name: /13 von 14/ }).click();
  await card.getByRole("button", { name: "Ansehen" }).click();
  await expect(p.getByText("13 von 14 passen.")).toBeVisible();
  const month = p.url().slice(-7);

  // The question is written, and a new one replaces the wrong one.
  await p.getByRole("button", { name: "Nachfragen" }).click();
  await expect(p.getByRole("dialog").getByRole("textbox")).toHaveValue(/Tom Brandt.*Prämie für die Messe von 200 Euro fehlt/s);
  await p.getByRole("dialog").getByRole("button", { name: "Fragen" }).click();
  await expect(p.getByText("Gefragt heute.")).toBeVisible();
  const right = await pdf(browser, `<p>Bäckerei Krume GmbH</p><h1>Abrechnung ${month.slice(5)}/${month.slice(0, 4)}</h1><p>Tom Brandt</p><p>Personal-Nr. 105</p><p>Gehalt 3.150,00</p><p>Prämie 200,00</p><p>Gesamt-Brutto 3.350,00</p>`);
  await p.getByLabel("Noch eine ablegen").setInputFiles({ name: "Brandt.pdf", mimeType: "application/pdf", buffer: right });
  await expect(p.getByText("Alle 14 passen.")).toBeVisible();
  await p.getByRole("button", { name: "Alle 14 austeilen" }).click();
  await expect(p.getByText("Alle haben ihre Abrechnung.")).toBeVisible();

  // On the phone, read in place. Nobody else gets to see it, not even the lead.
  const t = await as(browser, "tom.brandt", 390);
  await t.goto("/");
  const mine = t.locator("article", { hasText: "Deine Abrechnung" });
  await mine.getByRole("button").first().click();
  await mine.getByRole("button", { name: "Ansehen" }).click();
  await expect(t).toHaveURL(/payslips/);
  await expect.poll(() => t.getByRole("img", { name: /Abrechnung/ }).evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBeGreaterThan(1000);
  const lead = await as(browser, "lena.vogt");
  await lead.goto(new URL(t.url()).pathname);
  await expect(lead.getByText("gibt es nicht")).toBeVisible();
});

test("a paper for the landlord: said in a sentence, confirmed with one press, read by nobody else", async ({ browser }) => {
  const t = await as(browser, "tom.brandt", 390);
  await t.goto("/me");
  await t.getByRole("button", { name: "Bescheinigung" }).click();
  const sheet = t.getByRole("dialog");
  await expect(sheet.getByText("3.150 Euro brutto im Monat")).toBeVisible();
  // What is nobody's business goes, and the letter follows at once.
  await sheet.getByRole("button", { name: "Gehalt" }).click();
  await expect(sheet.getByText("3.150")).toHaveCount(0);
  await sheet.getByRole("button", { name: "Rita darum bitten" }).click();
  await expect(t.getByText("wartet auf ein Ja")).toBeVisible();

  const p = await as(browser, "rita.sommer");
  await p.goto("/");
  await p.getByRole("button", { name: "Tom Brandt braucht eine Bescheinigung für die Wohnung" }).click();
  await p.getByRole("button", { name: "Lesen" }).click();
  await expect(p.getByText("Er ist nicht gekündigt")).toBeVisible();
  await p.getByRole("button", { name: "Bestätigen und aushändigen" }).click();
  await expect(p).toHaveURL(/papers/);
  const paper = new URL(p.url()).pathname;

  await t.goto("/");
  await expect(t.getByText("Fertig: Bescheinigung für die Wohnung")).toBeVisible();
  await t.goto(paper);
  await expect(t.getByText("Rita Sommer", { exact: true })).toBeVisible();
  const made = await t.request.get(`/api${paper}.pdf`);
  expect((await made.body()).subarray(0, 5).toString()).toBe("%PDF-");
  const lead = await as(browser, "lena.vogt");
  expect((await lead.request.get(`/api${paper}.pdf`)).status()).toBe(404);
});

test("a question is answered once and is a house rule for the next one", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/settings#house");
  const box = p.locator("#house");
  await box.getByRole("button", { name: "Antworten" }).click();
  await box.getByLabel("Deine Antwort an Carla").fill("Ja, bis zu vier Wochen im Jahr innerhalb der EU. Sag uns zwei Wochen vorher Bescheid.");
  await box.getByLabel("Gilt für alle: als Hausregel behalten").check();
  await box.getByLabel(/Die Frage, ohne Persönliches/).fill("Darf ich eine Zeit lang aus dem Ausland arbeiten?");
  await box.getByRole("button", { name: "Antworten" }).click();
  await expect(box.getByText("Darf ich eine Zeit lang aus dem Ausland arbeiten?")).toBeVisible();

  const c = await as(browser, "carla.weiss", 390);
  await c.goto("/");
  await c.getByRole("button", { name: "Rita Sommer hat dir geantwortet" }).click();
  await expect(c.getByText("bis zu vier Wochen im Jahr")).toBeVisible();
  const t = await as(browser, "tom.brandt", 390);
  await t.goto("/me");
  await t.getByLabel("Was möchtest du wissen?").fill("Kann ich im Ausland arbeiten?");
  await expect(t.getByText("Sag uns zwei Wochen vorher Bescheid.")).toBeVisible();
});
