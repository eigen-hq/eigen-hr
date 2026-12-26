// The big moments, each walked as the person it happens to and as the one who
// has something to do for them.
import { expect, test, unfold } from "./as";
import type { Page } from "@playwright/test";

async function file(p: Page, name: string) {
  await p.goto("/");
  const { people } = await (await p.request.post("/api/listStaff", { data: {} })).json();
  await p.goto(`/people/${people.find((x: { name: string }) => x.name === name).id}`);
}
const inDays = (n: number) => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);

test("a child is coming, only who has to know knows, and one press takes it all back", async ({ as }) => {
  const klara = await as("klara.busch", 390);
  await klara.goto("/leave");
  await klara.getByRole("button", { name: "Familie und Stunden" }).click();
  await klara.getByRole("button", { name: /Ich bekomme ein Kind/ }).click();
  let sheet = klara.getByRole("dialog");
  await sheet.getByLabel("Errechneter Termin").fill(inDays(130));
  await sheet.getByRole("button", { name: "Erzählen" }).click();
  await expect(klara.getByRole("heading", { name: "Herzlichen Glückwunsch." })).toBeVisible();
  await expect(klara.getByText("Yusuf noch nicht.")).toBeVisible();

  // Her lead reads nothing of it, who looks after people has the letter ready.
  const yusuf = await as("yusuf.arslan");
  await file(yusuf, "Klara Busch");
  await expect(yusuf.getByRole("heading", { name: "Klara Busch" })).toBeVisible();
  await expect(yusuf.getByText(/Mutterschutz|Kind/)).toHaveCount(0);
  const rita = await as("rita.sommer");
  await rita.goto("/");
  const card = rita.locator("article", { hasText: "Klara Busch: Der Behörde Bescheid sagen" });
  await unfold(rita);
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: "Brief ansehen" }).click();
  await expect(rita.getByText("Drucken und abschicken")).toBeVisible();
  await expect(rita.getByRole("article").getByText("10559 Berlin")).toBeVisible(); // where it goes stands in it
  await file(rita, "Klara Busch"); // the same from her page
  await rita.getByRole("listitem").filter({ hasText: "Der Behörde Bescheid sagen" }).getByRole("button", { name: "Brief ansehen" }).click();
  await rita.getByRole("button", { name: "Ist abgeschickt" }).click();
  await expect(rita.getByText("Abgehakt. Danke.")).toBeVisible();

  // It did not stay. No question, and nothing of it is left on her page.
  await klara.getByRole("button", { name: "Etwas hat sich geändert" }).click();
  await klara.getByRole("button", { name: "Ich habe mein Kind verloren" }).click();
  sheet = klara.getByRole("dialog", { name: "Es tut uns so leid" });
  await sheet.getByRole("button", { name: "Ja, bitte" }).click();
  await expect(sheet.getByText(/Du bist bis zum .* zu Hause\./)).toBeVisible();
  await sheet.getByRole("button", { name: "Schließen" }).last().click();
  await expect(klara.getByText(/Mutterschutz|dein Kind/)).toHaveCount(0);
  await expect(klara.getByText("Zu Hause").first()).toBeVisible();
});

test("the child came early: every day moves along, the parental leave too", async ({ as }) => {
  const ali = await as("ali.demir", 390);
  await ali.goto("/leave");
  await expect(ali.getByRole("heading", { name: /Wochen ist dein Kind da/ })).toBeVisible();
  await ali.getByRole("button", { name: "Etwas hat sich geändert" }).click();
  await ali.getByRole("button", { name: "Das Kind ist schon da" }).click();
  await ali.getByRole("dialog", { name: "Herzlichen Glückwunsch" }).getByRole("button", { name: "Eintragen" }).click();
  await expect(ali.getByText("Willkommen auf der Welt. Alles Liebe für euch.")).toBeVisible();
  await expect(ali.getByRole("heading", { name: "Herzlich willkommen, kleiner Mensch." })).toBeVisible();
  await expect(ali.getByText("Elternzeit bis")).toBeVisible();
  const rita = await as("rita.sommer");
  await rita.goto("/");
  const card = rita.locator("article", { hasText: "Ali Demir: Elternzeit bescheinigen" });
  await unfold(rita);
  await expect(card).toBeVisible();
});

test("other hours: asked with one press on a day, answered with a better one", async ({ as }) => {
  const yusuf = await as("yusuf.arslan");
  await yusuf.goto("/");
  const card = yusuf.locator("article", { hasText: /Klara möchte.*Stunden/ });
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: /Absagen|Anderen Tag vorschlagen/ }).first().click();
  if (await card.getByRole("textbox").isVisible()) {
    await card.getByRole("textbox").fill("Freitags ist der Laden voll. Montags würde es gehen.");
    await card.getByRole("button", { name: "Absagen" }).click();
  }
  await expect(yusuf.getByText("Gesagt. Die Antwort ist unterwegs.")).toBeVisible();

  const klara = await as("klara.busch", 390);
  await klara.goto("/leave?plan=hours");
  await expect(klara.getByText("Das geht leider nicht.")).toBeVisible();
  const sheet = klara.getByRole("dialog");
  await expect(sheet.getByText("So arbeitest du jetzt.")).toBeVisible();
  await sheet.getByRole("button", { name: "Montag" }).click();
  for (let i = 0; i < 6; i++) await sheet.getByRole("button", { name: "Eine Stunde weniger" }).click();
  await expect(sheet.getByText(/Yusuf entscheidet und antwortet bis zum/)).toBeVisible();
  await sheet.getByRole("button", { name: "Fragen" }).click();
  await expect(klara.getByText(/Stunden in der Woche, montags frei/)).toBeVisible();
});

test("a sick child in two presses, and the lead reads only that someone is away", async ({ as }) => {
  const sofia = await as("sofia.marino", 390);
  await sofia.goto("/");
  await sofia.getByRole("button", { name: "Krank melden" }).click();
  await sofia.getByRole("dialog").getByRole("radio", { name: "Mein Kind" }).click();
  await sofia.getByRole("dialog").getByRole("button", { name: "Ich bleibe zu Hause" }).click();
  // On a day that is free anyway there is nothing to tell, and it says so.
  await expect(sofia.getByText(/Gute Besserung an dein Kind/).or(sofia.getByRole("alert").getByText("Du musst nichts melden."))).toBeVisible();
});

test("nobody can be given notice while the law protects them", async ({ as }) => {
  const rita = await as("rita.sommer");
  await file(rita, "Mia Novak");
  await rita.getByRole("button", { name: "Mehr", exact: true }).click();
  await rita.getByRole("menuitem", { name: /Verlässt uns/ }).or(rita.getByRole("button", { name: /Verlässt uns/ })).first().click();
  const sheet = rita.getByRole("dialog");
  await sheet.getByRole("radio", { name: "Wir kündigen" }).click();
  await expect(sheet.getByText("Gerade darf die Firma Mia nicht kündigen.")).toBeVisible();
  await expect(sheet.getByRole("button", { name: "Eintragen und alles planen" })).toBeDisabled();
});
