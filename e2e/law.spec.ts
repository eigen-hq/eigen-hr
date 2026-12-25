// Closing days, leave at its edges and terms that hold, walked as the people
// who meet them. Every date is counted from today.
import { expect, test, type Browser, type Page } from "@playwright/test";

const errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ viewport: { width, height: width < 500 ? 844 : 900 } });
  await c.addCookies([{ name: "as", value: who, url: `http://localhost:${process.env.PORT ?? 8099}` }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message + " " + p.url() + " " + (e.stack ?? "").slice(0, 600)));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));

/** The third Tuesday some months from now: never a public holiday in Berlin. */
function tuesday(months: number): string {
  const n = new Date(), first = new Date(n.getFullYear(), n.getMonth() + months, 1);
  return String(15 + ((9 - first.getDay()) % 7));
}
const months = async (p: Page, n: number) => {
  for (let i = 0; i < n; i++) await p.getByRole("dialog").getByRole("button", { name: "Nächster Monat" }).click();
};
const pick = (p: Page, day: string) => p.getByRole("dialog").getByRole("group", { name: "Tage" }).getByText(day, { exact: true }).click();

test("closing days: what they cost before the yes, on everyone's page after it, and gone again", async ({ browser }) => {
  const rita = await as(browser, "rita.sommer"), day = tuesday(6);
  await rita.goto("/team");
  await rita.getByRole("button", { name: "Noch welche eintragen" }).click();
  const sheet = rita.getByRole("dialog");
  await months(rita, 6);
  await pick(rita, day);
  await expect(sheet.getByText(/^1\d Menschen haben frei/)).toBeVisible();
  await sheet.getByRole("button", { name: "Büro" }).click();
  await expect(sheet.getByText(/^3 Menschen haben frei/)).toBeVisible();
  await sheet.getByRole("button", { name: "Alle", exact: true }).click();
  await sheet.getByLabel("Name").fill("Inventur");
  await sheet.getByRole("button", { name: "Eintragen und allen schreiben" }).click();
  await expect(rita.getByText("Eingetragen. Alle bekommen eine Mail.")).toBeVisible();
  const ali = await as(browser, "ali.demir", 390);
  await ali.goto("/leave");
  await expect(ali.getByText("Inventur")).toBeVisible();
  const row = rita.locator("#closing .a", { hasText: "Inventur" });
  await row.getByRole("button", { name: "Zurücknehmen" }).click();
  await row.getByRole("button", { name: "Doch öffnen, allen schreiben" }).click();
  await expect(row).toHaveCount(0);
  await ali.reload();
  await expect(ali.getByText("Kommt noch")).toBeVisible();
  await expect(ali.getByText("Inventur")).toHaveCount(0);
});

test("a move is agreed on at once, and a leave can be given back in part", async ({ browser }) => {
  const oskar = await as(browser, "oskar.lind", 390);
  await oskar.goto("/leave");
  await oskar.getByRole("button", { name: "Frei nehmen", exact: true }).click();
  const sheet = oskar.getByRole("dialog");
  await sheet.getByRole("radio", { name: "Anderes" }).click();
  await sheet.getByRole("radio", { name: "Umzug" }).click();
  await months(oskar, 5);
  await pick(oskar, tuesday(5));
  await expect(sheet.getByText("Dafür gibt es bei euch 1 Tag.")).toBeVisible();
  await sheet.getByRole("button", { name: "Eintragen" }).click();
  await expect(sheet).toHaveCount(0);
  await expect(oskar.getByText("Sonderurlaub")).toBeVisible();

  const lena = await as(browser, "lena.vogt", 390);
  await lena.goto("/leave");
  await lena.getByRole("button", { name: "Doch nicht" }).click();
  const back = lena.getByRole("dialog");
  const days = back.getByRole("group", { name: "Diese Tage zurückgeben" }).getByRole("button");
  await expect(back.getByRole("button", { name: "Alles zurückgeben" })).toBeVisible();
  for (let i = (await days.count()) - 1; i > 0; i--) await days.nth(i).click();
  await back.getByRole("button", { name: "1 Tag zurückgeben" }).click();
  await expect(lena.getByText("Zurückgegeben: 1 Tag.")).toBeVisible();
  await expect(lena.getByRole("button", { name: "Doch nicht" })).toHaveCount(1);
});

test("a lead names who answers while they are away", async ({ browser }) => {
  const p = await as(browser, "yusuf.arslan");
  await p.goto("/leave");
  await expect(p.getByText("Fragen aus deinem Team gehen dann an Jonas Reuter.")).toBeVisible();
  await p.getByLabel("Jemand anderes übernimmt").selectOption({ label: "Tom Brandt" });
  await expect(p.getByText("Fragen aus deinem Team gehen dann an Tom Brandt.")).toBeVisible();
});

test("a fixed term that would not hold is mended with one press before it is entered", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  const { people } = await (await p.request.post("/api/listStaff", { data: {} })).json();
  await p.goto(`/people/${people.find((x: { name: string }) => x.name === "Nele Friedrich").id}/terms`);
  const sheet = p.getByRole("dialog");
  await sheet.getByLabel("Vertrag").selectOption("fixed");
  await sheet.getByLabel("Endet am").fill(`${new Date().getFullYear() + 4}-01-31`);
  await expect(sheet.getByText("Das sind mehr als zwei Jahre")).toBeVisible();
  await sheet.getByRole("button", { name: /^Bis .* befristen$/ }).click();
  await expect(sheet.getByText("Das sind mehr als zwei Jahre")).toHaveCount(0);
  await expect(sheet.getByText(/^Die Probezeit geht bis/)).toBeVisible();
});
