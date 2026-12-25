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

test("a job gets its pay from what the same work earns here, and goes out complete", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/jobs");
  await p.getByRole("link", { name: /Verkäufer/ }).click();
  await expect(p.getByText("Vor dem Veröffentlichen kurz ansehen")).toBeVisible();
  await p.getByRole("button", { name: "Ergänzen" }).click();
  await p.getByRole("button", { name: "Spanne nehmen" }).click();
  await expect(p.getByLabel("Von, in Euro")).toHaveValue("2.150");
  await p.getByRole("button", { name: "Speichern" }).click();
  await expect(p.getByText("Bereit zum Veröffentlichen")).toBeVisible();
  await p.getByRole("button", { name: "Veröffentlichen" }).click();
  await p.getByRole("button", { name: "Text für die Arbeitsagentur" }).click();
  await expect(p.getByLabel("Der Text der Anzeige")).toHaveValue(/Arbeitsort: Beispielweg 12, 10999 Berlin.*Gehalt: 2\.150 bis 2\.300 Euro im Monat/s);

  // A stranger on the phone reads it, and the way to apply is in reach.
  const x = await as(browser, "", 390);
  await x.goto("/join/verkaeufer");
  await expect(x.getByText("2.150 bis 2.300 Euro im Monat").first()).toBeInViewport();
  await x.getByRole("link", { name: "Bewerben" }).click();
  await expect(x.getByLabel("Dein Name")).toBeInViewport();
});

test("everything about oneself in one file, and nobody else's", async ({ browser }) => {
  const t = await as(browser, "tom.brandt", 390);
  await t.goto("/me");
  await t.getByRole("button", { name: "Mehr", exact: true }).click();
  await t.getByRole("menuitem", { name: /Meine Daten mitnehmen/ }).click();
  const file = t.waitForEvent("download");
  await t.getByRole("dialog").getByRole("link", { name: "Herunterladen" }).click();
  expect((await file).suggestedFilename()).toMatch(/\.zip$/);
  const mine = new URL((await file).url()).pathname;
  const lead = await as(browser, "lena.vogt");
  expect((await lead.request.get(mine)).status()).toBe(403);
  expect((await lead.request.get("/api/archive/company.zip")).status()).toBe(403);
});

test("a pay round: counted, one set apart, written with one press, and told when HR says so", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/payroll");
  await p.getByRole("link", { name: /Gehaltsrunde/ }).click();
  // It starts from the last round, and one person gets more.
  await expect(p.getByLabel("Prozent mehr für alle")).toHaveValue("3");
  await expect(p.getByLabel("Neues Gehalt für Tom Brandt")).toHaveValue("3.245");
  await p.getByLabel("Neues Gehalt für Klara Busch").fill("2.800");
  await p.getByLabel("Neues Gehalt für Klara Busch").press("Tab");
  await expect(p.getByText("+180 €, 6,9 %")).toBeVisible();
  await p.getByRole("button", { name: "14 Gehälter anheben" }).click();
  await expect(p.getByText("Die Briefe liegen bereit.")).toBeVisible();

  // Nobody reads it in their file before the letter is out.
  const k = await as(browser, "klara.busch", 390);
  const file = () => k.request.post("/api/getPerson", { data: {} }).then((r) => r.text());
  expect(await file()).not.toContain("280000");
  await p.getByRole("button", { name: "Alle 14 austeilen" }).click();
  await expect(p.getByRole("heading", { name: "Alle haben ihren Brief." })).toBeVisible();
  expect(await file()).toContain("280000");
  await k.goto("/");
  const card = k.locator("article", { hasText: "Du bekommst mehr Gehalt" });
  if (!(await card.getByRole("button", { name: "Lesen" }).isVisible())) await card.getByRole("button").first().click();
  await card.getByRole("button", { name: "Lesen" }).click();
  await expect(k.getByText("2.800 Euro", { exact: true })).toBeVisible();
  await k.getByRole("button", { name: "Ja, habe ich" }).click();
  await expect(k.getByText("Hast du ihn gelesen?")).toHaveCount(0);
});
