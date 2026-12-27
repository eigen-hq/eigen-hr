// Somebody gets hurt at work: from one sentence to the report that is out.
import { day, expect, test, unfold } from "./as";

test("one sentence is written down, and the report is ready before it is due", async ({ as }) => {
  const tom = await as("tom.brandt", 390);
  await tom.goto("/");
  await tom.getByRole("button", { name: "Unfall melden" }).click();
  const sheet = tom.getByRole("dialog");
  await sheet.getByLabel(/Was ist passiert/).fill("Heute um 0:10 am Ofen den linken Unterarm verbrannt, Oskar hat gekühlt");
  await sheet.getByRole("button", { name: "Aufschreiben" }).click();
  await expect(sheet.getByText("0:10 Uhr")).toBeVisible();
  await expect(sheet.getByText("linken Unterarm verbrannt")).toBeVisible();
  await expect(sheet.getByText("Hat es jemand gesehen?")).toBeVisible(); // the only thing he did not say
  await sheet.getByRole("button", { name: "Niemand" }).click();
  await expect(sheet.getByText("Durchgangsarzt")).toBeVisible();
  await sheet.getByRole("button", { name: "Ich kann nicht arbeiten" }).click();
  await sheet.getByText("Ich weiß schon mehr").click();
  await sheet.getByLabel("Voraussichtlich bis").fill(day(5));
  await sheet.getByRole("button", { name: "Krank melden" }).click();
  await expect(sheet).toHaveCount(0); // he said what it comes from, so nobody asks

  const rita = await as("rita.sommer");
  await rita.goto("/");
  const card = rita.locator("article", { hasText: "Den Unfall von Tom melden, bis" });
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: "Meldung ansehen" }).click();
  await expect(rita.getByRole("heading", { name: "Der Unfall von Tom heute" })).toBeVisible();
  await rita.getByLabel(/^Unfallversicherung/).selectOption({ index: 1 });
  await rita.getByLabel("Unternehmensnummer").fill("123 456 789");
  await rita.getByRole("button", { name: "Merken" }).click();
  await rita.getByLabel("Wo wurde die Verletzung zuerst behandelt?").fill("Praxis Dr. Beispiel, Berlin");
  await rita.getByRole("button", { name: "Eintragen" }).click();
  await rita.getByRole("button", { name: "Nein, gleich aufgehört" }).click();
  await rita.getByRole("button", { name: "Nichts davon" }).click();
  await rita.getByRole("button", { name: "Eintragen" }).click();
  const later = rita.getByRole("button", { name: "Später" }); // on a day off the hours are open too
  await expect(later.or(rita.getByText("Alles da, jetzt melden"))).toBeVisible();
  if (await later.count()) await later.click();
  const paper = rita.getByRole("article");
  await expect(paper).toContainText("123 456 789");
  await expect(paper).toContainText("ja, gleich");
  await rita.getByRole("button", { name: "Ist gemeldet" }).click();
  await expect(rita.getByText(/Der Unfallversicherung gemeldet am/)).toBeVisible();
  await rita.goto("/");
  await expect(rita.getByText("Den Unfall von Hana melden")).toBeVisible();
  await expect(card).toHaveCount(0);

  await tom.goto("/me");
  await tom.getByRole("link", { name: /gemeldet/ }).click(); // his right to what the report says
  await expect(tom.getByRole("article")).toContainText("Praxis Dr. Beispiel, Berlin");
  const lena = await as("lena.vogt");
  await lena.goto(new URL(tom.url()).pathname);
  await expect(lena.getByText("Was genau war, steht nur bei Tom")).toBeVisible();
  await expect(lena.getByText("Unterarm")).toHaveCount(0);
});

test("a lead writes it down for someone, and what helps goes into the briefing", async ({ as }) => {
  const lena = await as("lena.vogt");
  await lena.goto("/");
  await lena.getByRole("button", { name: "Unfall melden" }).click();
  const sheet = lena.getByRole("dialog");
  await sheet.getByLabel(/Was ist passiert/).fill("Mia hat sich heute an der Teigmaschine in den Finger geschnitten");
  await expect(sheet.getByLabel("Wer hat sich verletzt?")).toHaveValue(/./); // the name was in the sentence
  await sheet.getByRole("button", { name: "Aufschreiben" }).click();
  await expect(sheet).toContainText("Der Unfall von Mia");
  for (const wait of ["Um wie viel Uhr", "Wer hat geholfen", "Hat es jemand gesehen"]) {
    await expect(sheet.getByText(wait)).toBeVisible();
    await sheet.getByRole("button", { name: "Weiß ich nicht" }).click();
  }
  await sheet.getByRole("button", { name: "Fertig" }).click();

  const card = lena.locator("article", { hasText: "Was hilft, damit das nicht wieder passiert?" });
  await unfold(lena);
  await expect(async () => { // one lesson at a time: Tom's stands there until the list is fresh
    await card.getByRole("button").first().click();
    await expect(card).toContainText("Mia hat sich heute verletzt", { timeout: 500 });
  }).toPass();
  await card.getByRole("button", { name: "In die Unterweisung aufnehmen" }).click();
  await card.getByLabel("Ein Satz dazu").fill("Der Schutz bleibt an der Maschine, auch beim Putzen.");
  await card.getByRole("button", { name: "In die Unterweisung aufnehmen" }).click();
  await expect(lena.getByText("Mia hat sich heute verletzt")).toHaveCount(0);
  const { topics } = await (await lena.request.post("/api/getProofs", { data: {} })).json();
  await lena.goto(`/read/${topics.find((x: { title: string }) => x.title === "Sicher arbeiten").id}`);
  await expect(lena.getByText("Der Schutz bleibt an der Maschine, auch beim Putzen.")).toBeVisible();
});

test("ill after an accident: one question, and the pay office learns the reason", async ({ as }) => {
  const oskar = await as("oskar.lind", 390);
  await oskar.request.post("/api/noteAccident", { data: { what: "In der Backstube ausgerutscht", day: day(-1) } });
  await oskar.goto("/");
  await oskar.getByRole("button", { name: "Krank melden" }).click();
  await oskar.getByRole("dialog").getByRole("button", { name: "Krank melden" }).click();
  const ask = oskar.getByRole("dialog", { name: "Kommt das von dem Unfall gestern?" });
  await ask.getByRole("button", { name: "Ja, davon" }).click();
  await expect(ask).toHaveCount(0);
  const rita = await as("rita.sommer");
  // On a month's last Sunday it begins with the next one.
  const months = await Promise.all([day(0), day(3)].map(async (d) => (await rita.request.post("/api/getMonth", { data: { month: d.slice(0, 7) } })).text()));
  expect(months.join()).toContain('"work":true');
});

test("a customer slips: no accident of ours, and the liability insurance has to know", async ({ as }) => {
  const sofia = await as("sofia.marino", 390);
  await sofia.goto("/");
  await sofia.getByRole("button", { name: "Unfall melden" }).click();
  const sheet = sofia.getByRole("dialog");
  await sheet.getByLabel(/Was ist passiert/).fill("Heute um 0:10 vor der Theke ausgerutscht, Paul hat geholfen");
  await sheet.getByLabel("Wer hat sich verletzt?").selectOption("outside");
  await sheet.getByLabel("Name, oder wer es war").fill("Frau Kranz");
  await sheet.getByRole("button", { name: "Aufschreiben" }).click();
  await expect(sheet.getByText("Für welche Firma war Frau Kranz da?")).toBeVisible();
  await sheet.getByRole("button", { name: "Kundschaft oder Besuch" }).click();
  await expect(sheet.getByText(/Zuständig ist eure Haftpflichtversicherung/)).toBeVisible();
  await sheet.getByRole("button", { name: "Fertig" }).click();

  const rita = await as("rita.sommer");
  await rita.goto("/");
  await unfold(rita); // on a full day it is not among the first
  const card = rita.locator("article", { hasText: "Eurer Haftpflichtversicherung Bescheid sagen, bis" });
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: "Eintrag ansehen" }).click();
  await expect(rita.getByRole("heading", { name: "Unfall heute: Frau Kranz" })).toBeVisible();
  await rita.getByRole("button", { name: "Bescheid ist gesagt" }).click();
  await expect(rita.getByText(/Bescheid gesagt am/)).toBeVisible();
  await rita.goto("/");
  await unfold(rita);
  await expect(card).toHaveCount(0);
});
