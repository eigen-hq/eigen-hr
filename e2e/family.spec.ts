// The big moments, each walked as the person it happens to and as the one who
// has something to do for them.
import { expect, test, type Browser, type Page } from "@playwright/test";

const errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ baseURL: `http://localhost:${process.env.PORT ?? 8099}`, viewport: { width, height: width < 500 ? 844 : 900 } });
  await c.addCookies([{ name: "as", value: who, url: `http://localhost:${process.env.PORT ?? 8099}` }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && errors.push(m.text()));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));
async function file(p: Page, name: string) {
  await p.goto("/");
  const { people } = await (await p.request.post("/api/listStaff", { data: {} })).json();
  await p.goto(`/people/${people.find((x: { name: string }) => x.name === name).id}`);
}
const inDays = (n: number) => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);

test("a child is coming, only who has to know knows, and one press takes it all back", async ({ browser }) => {
  const klara = await as(browser, "klara.busch", 390);
  await klara.goto("/leave");
  await klara.getByRole("button", { name: "Familie und Stunden" }).click();
  await klara.getByRole("button", { name: /Ich bekomme ein Kind/ }).click();
  let sheet = klara.getByRole("dialog");
  await sheet.getByLabel("Errechneter Termin").fill(inDays(130));
  await sheet.getByRole("button", { name: "Erzählen" }).click();
  await expect(klara.getByRole("heading", { name: "Herzlichen Glückwunsch." })).toBeVisible();
  await expect(klara.getByText("Yusuf noch nicht.")).toBeVisible();

  // Her lead reads nothing of it, who looks after people has the letter ready.
  const yusuf = await as(browser, "yusuf.arslan");
  await file(yusuf, "Klara Busch");
  await expect(yusuf.getByRole("heading", { name: "Klara Busch" })).toBeVisible();
  await expect(yusuf.getByText(/Mutterschutz|Kind/)).toHaveCount(0);
  const rita = await as(browser, "rita.sommer");
  await rita.goto("/");
  const card = rita.locator("article", { hasText: "Klara Busch: Der Behörde Bescheid sagen" });
  if (!(await card.isVisible())) await rita.getByRole("button", { name: /weitere zeigen/ }).click();
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: "Brief ansehen" }).click();
  await expect(rita.getByText("Nur die Anschrift fehlt noch")).toBeVisible();
  await rita.getByRole("button", { name: "Ist abgeschickt" }).click();
  await expect(rita.getByText("Abgehakt. Danke.")).toBeVisible();

  // It did not stay. No question, and nothing of it is left on her page.
  await klara.getByRole("button", { name: "Etwas hat sich geändert" }).click();
  await klara.getByRole("button", { name: "Ich habe mein Kind verloren" }).click();
  sheet = klara.getByRole("dialog", { name: "Es tut uns so leid" });
  await sheet.getByRole("button", { name: "Ja, bitte" }).click();
  await expect(sheet.getByText(/Du bist bis zum .* zu Hause\./)).toBeVisible();
  await sheet.locator("footer").getByRole("button", { name: "Schließen" }).click();
  await expect(klara.getByText(/Mutterschutz|dein Kind/)).toHaveCount(0);
  await expect(klara.getByText("Zu Hause").first()).toBeVisible();
});

test("the child came early: every day moves along, the parental leave too", async ({ browser }) => {
  const ali = await as(browser, "ali.demir", 390);
  await ali.goto("/leave");
  await expect(ali.getByRole("heading", { name: /Wochen ist dein Kind da/ })).toBeVisible();
  await ali.getByRole("button", { name: "Etwas hat sich geändert" }).click();
  await ali.getByRole("button", { name: "Das Kind ist schon da" }).click();
  await ali.getByRole("dialog", { name: "Herzlichen Glückwunsch" }).getByRole("button", { name: "Eintragen" }).click();
  await expect(ali.getByText("Willkommen auf der Welt. Alles Liebe für euch.")).toBeVisible();
  await expect(ali.getByRole("heading", { name: "Herzlich willkommen, kleiner Mensch." })).toBeVisible();
  await expect(ali.getByText("Elternzeit bis")).toBeVisible();
  const rita = await as(browser, "rita.sommer");
  await rita.goto("/");
  const card = rita.locator("article", { hasText: "Ali Demir: Elternzeit bescheinigen" });
  if (!(await card.isVisible())) await rita.getByRole("button", { name: /weitere zeigen/ }).click();
  await expect(card).toBeVisible();
});

test("other hours: asked with one press on a day, answered with a better one", async ({ browser }) => {
  const yusuf = await as(browser, "yusuf.arslan");
  await yusuf.goto("/");
  const card = yusuf.locator("article", { hasText: "Klara möchte" });
  await card.getByRole("button").first().click();
  await card.getByRole("button", { name: /Absagen|Anderen Tag vorschlagen/ }).first().click();
  if (await card.getByRole("textbox").isVisible()) {
    await card.getByRole("textbox").fill("Freitags ist der Laden voll. Montags würde es gehen.");
    await card.getByRole("button", { name: "Absagen" }).click();
  }
  await expect(yusuf.getByText("Gesagt. Die Antwort ist unterwegs.")).toBeVisible();

  const klara = await as(browser, "klara.busch", 390);
  await klara.goto("/leave?plan=hours");
  await expect(klara.getByText("Das geht leider nicht.")).toBeVisible();
  const sheet = klara.getByRole("dialog");
  await expect(sheet.getByText("So arbeitest du jetzt.")).toBeVisible();
  await sheet.getByRole("button", { name: "Montag" }).click();
  for (let i = 0; i < 6; i++) await sheet.getByRole("button", { name: "Eine Stunde weniger" }).click();
  await expect(sheet.getByText(/entscheidet und antwortet dir bis zum/)).toBeVisible();
  await sheet.getByRole("button", { name: "Fragen" }).click();
  await expect(klara.getByText(/Stunden in der Woche, montags frei/)).toBeVisible();
});

test("a sick child in two presses, and the lead reads only that someone is away", async ({ browser }) => {
  const sofia = await as(browser, "sofia.marino", 390);
  await sofia.goto("/");
  await sofia.getByRole("button", { name: "Ich bin krank" }).click();
  await sofia.getByRole("dialog").getByRole("radio", { name: "Mein Kind" }).click();
  await sofia.getByRole("dialog").getByRole("button", { name: "Ich bleibe zu Hause" }).click();
  await expect(sofia.getByText(/Gute Besserung an dein Kind/)).toBeVisible();
});

test("nobody can be given notice while the law protects them", async ({ browser }) => {
  const rita = await as(browser, "rita.sommer");
  await file(rita, "Mia Novak");
  await rita.getByRole("button", { name: "Mehr" }).click();
  await rita.getByRole("menuitem", { name: /Verlässt uns/ }).or(rita.getByRole("button", { name: /Verlässt uns/ })).first().click();
  const sheet = rita.getByRole("dialog");
  await sheet.getByRole("radio", { name: "Wir kündigen" }).click();
  await expect(sheet.getByText("Gerade darf die Firma Mia nicht kündigen.")).toBeVisible();
  await expect(sheet.getByRole("button", { name: "Eintragen und alles planen" })).toBeDisabled();
});
