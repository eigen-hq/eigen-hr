// What people do here most, done as they do it. The example is made anew for
// every run and lies around today, so no test names a date.
import { expect, test, unfold } from "./as";

test("leave that is in nobody's way is settled at once", async ({ as }) => {
  const p = await as("sofia.marino");
  await p.goto("/leave");
  await p.getByRole("button", { name: "Frei nehmen", exact: true }).click();
  const sheet = p.getByRole("dialog");
  // Two months on, nobody has plans yet.
  await sheet.getByRole("group", { name: "Monat" }).getByRole("button").nth(4).click();
  // Six weeks stand there: where a month begins on a Monday, the twelfth of the next one does too, below its own.
  await sheet.getByRole("group", { name: "Tage" }).getByText("12", { exact: true }).first().click();
  await sheet.getByRole("group", { name: "Tage" }).getByText("18", { exact: true }).click();
  await expect(sheet.getByText("Passt für alle.")).toBeVisible();
  await sheet.getByRole("button", { name: "Urlaub nehmen" }).click();
  await expect(p.getByText("Steht. Schöne freie Tage!")).toBeVisible();
  await expect(sheet).toHaveCount(0);
});

test("a week off is one sentence", async ({ as }) => {
  const p = await as("sofia.marino", 390);
  await p.goto("/");
  await p.getByRole("button", { name: "Frei nehmen", exact: true }).click();
  // From April to July the year to come: with the week above, this year's days would not be enough.
  const [year, month] = [new Date().getFullYear(), new Date().getMonth()], short = month > 2 && month < 7;
  const sheet = p.getByRole("dialog"), then = new Date(year, short ? 13 : month + 5, 1).toLocaleDateString("de", { month: "long" });
  await sheet.getByRole("textbox").first().fill(`eine Woche im ${then}`);
  await expect(sheet.getByText("Passt für alle.")).toBeVisible();
  await expect(sheet.getByText(new RegExp(then))).not.toHaveCount(0);
  await sheet.getByRole("textbox").first().press("Enter");
  await expect(sheet.getByRole("button", { name: "Urlaub nehmen" })).toBeFocused();
  await p.keyboard.press("Enter");
  await expect(p.getByText("Steht. Schöne freie Tage!")).toBeVisible();
});

test("whoever is hired has a contract at once, and its gaps are filled in beside it", async ({ as }) => {
  const p = await as("rita.sommer");
  await p.goto("/people?hire=1");
  const sheet = p.getByRole("dialog");
  await sheet.getByLabel("Name", { exact: true }).fill("Nele Wagner");
  await sheet.getByRole("button", { name: "Einstellen" }).click();
  await expect(p.getByText("Etwas fehlt noch")).toBeVisible();
  await p.getByLabel("Als was?").fill("Bäckerin");
  await p.getByLabel("Straße und Nummer").fill("Hauptstraße 3");
  await p.getByLabel("Postleitzahl und Ort").fill("10115 Berlin");
  await p.getByLabel("Gehalt im Monat, brutto").fill("2.900");
  await p.getByRole("button", { name: "In den Vertrag" }).click();
  await expect(p.getByText("Bereit zum Schicken")).toBeVisible();
  await expect(p.getByRole("article").getByText("Du arbeitest als Bäckerin.")).toBeVisible();
});

test("a wish in the way comes with other days, for the lead to suggest", async ({ as }) => {
  const p = await as("lena.vogt");
  await p.goto("/");
  const card = p.locator("article", { hasText: "Tom möchte" });
  await card.getByRole("button").first().click(); // an answer that is ready stands open above it
  await expect(card.getByText("ist schon Mia, Oskar und Ali weg").or(card.getByText("weg. Dann wäre zu wenig vom Team da"))).toBeVisible();
  await card.getByRole("button", { name: "Andere Tage vorschlagen" }).click();
  await expect(p.getByText("Gesagt. Die Antwort ist unterwegs.")).toBeVisible();
  await expect(p.locator("article", { hasText: "Tom möchte" })).toHaveCount(0);
  // A mail from this morning still links to it.
  await p.goto("/?wait=leave_settled");
  await expect(p.getByText("Was du öffnen wolltest, ist schon erledigt.")).toBeVisible();
  const t = await as("tom.brandt");
  await t.goto("/leave");
  await expect(t.getByText("würde es gehen, magst du das nehmen?")).toBeVisible();
});

test("a day is right with one press, or changed and booked on a project", async ({ as }) => {
  const p = await as("mia.novak");
  await p.goto("/time");
  await p.getByRole("button", { name: /bestätigen$/ }).or(p.getByRole("link", { name: "Ansehen" })).first().waitFor();
  if (!(await p.getByRole("button", { name: /bestätigen$/ }).isVisible())) await p.getByRole("link", { name: "Ansehen" }).click();
  await p.getByRole("button", { name: /bestätigen$/ }).click();
  await expect(p.getByText("Danke, die Tage zählen.")).toBeVisible();
  await p.getByRole("link", { name: "Woche davor" }).click();
  await p.locator("ol.week button.day").first().click();
  const sheet = p.getByRole("dialog");
  await sheet.getByRole("button", { name: "Zeit auf ein Projekt buchen" }).click();
  await sheet.getByRole("combobox").first().selectOption({ label: "Neue Rezepte" });
  await sheet.getByRole("button", { name: "Tag so eintragen" }).click();
  await expect(sheet).toHaveCount(0);
  await expect(p.getByText("Neue Rezepte").first()).toBeVisible();
});

test("ill in two presses on a phone, and back again", async ({ as }) => {
  const p = await as("ali.demir", 390);
  await p.goto("/");
  await p.getByRole("button", { name: "Krank melden" }).click();
  await p.getByRole("dialog").getByRole("button", { name: "Krank melden" }).click();
  // He is reported already. As he has shifts to come, one more question that may wait.
  const ends = p.getByRole("dialog", { name: "Bis wann, ungefähr?" });
  await expect(ends.getByText("Du stehst noch")).toBeVisible();
  await ends.getByRole("radio", { name: "Drei Tage" }).click();
  await ends.getByRole("button", { name: "Eintragen" }).click();
  await expect(p.getByText("jemand kann einspringen", { exact: false })).toBeVisible();
  await expect(p.getByRole("heading", { name: /Gute Besserung/ })).toBeVisible();
  await p.getByRole("button", { name: "Ich bin wieder da" }).click();
  await expect(p.getByText("Schön, dass du wieder da bist.")).toBeVisible();
});

test("someone new: a file, a contract to send, the payroll office told", async ({ as }) => {
  const p = await as("rita.sommer", 390);
  await p.goto("/people?new=1");
  const sheet = p.getByRole("dialog");
  await sheet.getByLabel("Name").fill("Emil Sander");
  await sheet.getByLabel("Aufgabe").fill("Bäcker");
  await sheet.getByLabel("Team").fill("Backstube");
  await sheet.getByLabel("Stunden in der Woche").fill("38,5");
  await sheet.getByLabel("Gehalt im Monat").fill("3.050");
  await sheet.getByLabel(/Private Mailadresse/).fill("emil@post.example");
  await sheet.getByRole("button", { name: "Einstellen" }).click();
  // The contract is what comes next, so it is written and open.
  // It says so itself, and once more at a glance beside it.
  await expect(p.getByRole("article").getByText("3.050,00 Euro brutto im Monat")).toBeVisible();
  await expect(p.getByText("3.050,00 Euro brutto im Monat", { exact: true })).toBeVisible();
  await expect(p.getByText("38,5 Stunden")).toBeVisible();
  await p.getByRole("link", { name: "Emil Sander" }).click();
  await expect(p.getByRole("heading", { name: "Emil Sander" })).toBeVisible();
  await p.getByRole("button", { name: "Dem Lohnbüro schicken" }).click();
  await expect(p.getByText("Die Mail ans Lohnbüro ist unterwegs.")).toBeVisible();
});

test("a lead asks for somebody, and one yes hires them", async ({ as }) => {
  const l = await as("yusuf.arslan", 390);
  await l.goto("/people");
  await l.getByRole("button", { name: "Jemanden einstellen" }).click();
  const sheet = l.getByRole("dialog");
  await sheet.getByLabel("Name", { exact: true }).fill("Lina Roth");
  await sheet.getByLabel("Aufgabe").fill("Fahrerin");
  await sheet.getByLabel("Stunden in der Woche").fill("20");
  await sheet.getByRole("radio", { name: "je Stunde" }).click();
  await sheet.getByLabel("Lohn je Stunde").fill("9");
  await sheet.getByRole("button", { name: "Um ein Ja bitten" }).click();
  await expect(sheet.getByText(/9 Euro die Stunde sind zu wenig.*Das liegt jetzt bei Rita Sommer/s)).toBeVisible();
  await sheet.getByRole("button", { name: "Noch etwas ändern" }).click();
  await sheet.getByLabel("Lohn je Stunde").fill("17");
  await sheet.getByRole("button", { name: "Um ein Ja bitten" }).click();
  await expect(sheet.getByText("Das liegt jetzt bei Rita Sommer")).toBeVisible();
  await expect(sheet.getByText("zu wenig")).toHaveCount(0);
  await l.goto("/");
  await expect(l.getByText(/Lina Roth einstellen, ab dem/)).toBeVisible();
  const p = await as("rita.sommer");
  await p.goto("/");
  const card = p.getByRole("article", { name: "Lina Roth einstellen" });
  await expect(card).toHaveCount(1);
  await expect(card.getByText("17 € je Stunde")).toBeVisible();
  await card.getByRole("button", { name: "Einstellen" }).click();
  await expect(p.getByText("Erledigt.")).toBeVisible();
  await l.goto("/people");
  await expect(l.getByRole("button", { name: /Lina Roth/ })).toBeVisible();
});

test("an application comes in from outside and gets an answer", async ({ as }) => {
  const out = await as("");
  await out.goto("/join/baecker");
  await out.getByLabel("Dein Name").fill("Mara Lenz");
  await out.getByLabel("Deine Mailadresse").fill("mara@post.example");
  await out.getByLabel(/Warum du/).fill("Ich habe sechs Jahre in einer Backstube gearbeitet und fange gern um vier Uhr an.");
  await out.getByRole("button", { name: "Abschicken" }).click();
  await expect(out.getByText("Danke, das ist angekommen")).toBeVisible();
  const p = await as("rita.sommer");
  await p.goto("/jobs");
  await p.getByRole("link", { name: /Bäcker/ }).click();
  await p.getByRole("link", { name: /Mara Lenz/ }).click();
  await expect(p.getByText("Ich zitiere nur, was dasteht.")).toBeVisible();
  await p.getByRole("button", { name: "Absagen" }).click();
  await p.getByRole("dialog").getByRole("button", { name: "Senden" }).click();
  await expect(p.getByText(/Alles darüber wird am .* gelöscht/)).toBeVisible();
});

test("the month goes to the payroll office, and opens again", async ({ as }) => {
  const p = await as("rita.sommer");
  await p.goto("/payroll");
  await p.getByRole("button", { name: "Übergeben" }).click();
  await expect(p.getByRole("dialog").getByText("anbei die Angaben für die Lohnabrechnung")).toBeVisible(); // read before it goes
  await p.getByRole("dialog").getByRole("button", { name: "Schicken und schließen" }).click();
  await expect(p.getByRole("heading", { name: /ist übergeben/ })).toBeVisible();
  await p.getByRole("button", { name: "Wieder öffnen" }).click();
  await expect(p.getByRole("button", { name: "Übergeben" })).toBeVisible();
});

test("a whole list of staff goes in at once", async ({ as }) => {
  const p = await as("rita.sommer");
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
  // Another app's assistant leads here with what it knows: the ref.
  const at = new URL(p.url()).pathname;
  await p.goto("/to" + at.replace("/people/", "/person/"));
  await expect(p.getByText("3,5 Tage übrig")).toBeVisible();
  expect(new URL(p.url()).pathname).toBe(at);
});

test("nobody opens what is not theirs", async ({ as }) => {
  const p = await as("tom.brandt");
  for (const path of ["/payroll", "/settings", "/people"]) {
    await p.goto(path);
    await expect(p.locator("main")).not.toContainText(/€|Bankverbindung DE/);
  }
  await p.goto("/people");
  await expect(p.getByRole("link", { name: "Lohn" })).toHaveCount(0);
});

test("accounts of nobody who works here are asked about once, one after the other", async ({ as }) => {
  const p = await as("rita.sommer", 390);
  await p.goto("/");
  // As on the day their accounts came.
  const { people } = await (await p.request.post("/api/listStaff", { data: {} })).json();
  const guests = people.filter((x: { stage: string }) => x.stage === "aside");
  expect(guests.map((x: { name: string }) => x.name)).toEqual(["Pia Roth", "Sabine Kern"]);
  for (const x of guests) expect((await p.request.post("/api/keepAside", { data: { person: x.id, aside: false } })).status()).toBe(200);
  await p.goto("/");
  await unfold(p); // the others have their files, so it can wait
  await expect(p.getByText("Seit wann arbeiten diese 2 hier?")).toBeVisible();
  await p.goto("/people?new=1");
  const sheet = p.getByRole("dialog");
  await expect(sheet.getByText("Seit wann ist Pia dabei?")).toBeVisible();
  await sheet.getByRole("button", { name: "Arbeitet nicht hier" }).click();
  await expect(sheet.getByText("Seit wann ist Sabine dabei?")).toBeVisible();
  await expect(sheet.getByText("Pia Roth arbeitet nicht hier. Ich frage nicht mehr danach.")).toBeVisible();
  await sheet.getByRole("button", { name: "Arbeitet nicht hier" }).click();
  await expect(sheet).toHaveCount(0);
  // Pia starts here after all.
  await p.getByText("2 Konten gehören zu niemandem, der hier arbeitet").click();
  await p.getByRole("button", { name: /Pia Roth/ }).click();
  await sheet.getByLabel("Erster Tag").fill("2024-03-01");
  await sheet.getByRole("button", { name: "Eintragen" }).click();
  await expect(p.getByRole("heading", { name: "Pia Roth" })).toBeVisible();
  const s = await as("sabine.kern");
  await s.goto("/");
  await expect(s.getByText("Du bist hier als jemand von außen eingetragen")).toBeVisible();
});

test("the line finds a colleague, and how things are done here", async ({ as }) => {
  const p = await as("tom.brandt");
  await p.goto("/");
  // Where it would lie over a button it is folded into its face; the shortcut opens it anywhere.
  const type = async (words: string) => {
    await p.getByRole("heading").first().waitFor();
    await p.keyboard.press("Control+k");
    await p.getByRole("textbox", { name: "Frag, erzähl oder such etwas" }).fill(words);
  };
  await type("novak");
  await p.getByRole("option", { name: "Mia Novak" }).click();
  // Her file is not Tom's to open: he sees who she is and how to reach her.
  await expect(p.getByRole("dialog", { name: "Mia Novak" }).getByRole("link", { name: "@" })).toBeVisible();
  await p.keyboard.press("Escape");
  await expect(p).toHaveURL(/\/people$/);
  await type("Wer zahlt Arbeitskleidung?");
  await p.getByRole("option", { name: "Wer zahlt die Arbeitskleidung?" }).click();
  // It stands open there, nothing to look for twice.
  await expect(p.locator("details[open]", { hasText: "Wer zahlt die Arbeitskleidung?" })).toBeInViewport();
});
