// The clock on the wall, from putting it up to a day pressed on it, and the
// hours account that shows how it came about.
import { expect, test, type Browser, type Page } from "@playwright/test";

const errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ viewport: { width, height: width < 500 ? 844 : 900 } });
  if (who) await c.addCookies([{ name: "as", value: who, url: `http://localhost:${process.env.PORT ?? 8099}` }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));
const ask = async (p: Page, op: string, input = {}) => (await p.request.post(`/api/${op}`, { data: input })).json();
const type = async (p: Page, digits: string) => {
  for (const d of digits) await p.getByRole("button", { name: d, exact: true }).click();
};
/** +2:30 h in minutes. */
const min = (s: string) => {
  const [, sign, h, m] = /([+−]?)(\d+):(\d\d)/.exec(s)!;
  return (+h! * 60 + +m!) * (sign === "−" ? -1 : 1);
};

test("a clock goes up in one press, and a shift starts on it, with and without a network", async ({ browser }) => {
  const lead = await as(browser, "sofia.marino", 390);
  await lead.goto("/settings");
  await lead.getByRole("button", { name: "Uhr aufhängen" }).click();
  await expect(lead.getByRole("dialog", { name: "Laden Kreuzberg" }).getByRole("img", { name: "Code mit dem Link der Uhr" })).toBeVisible();
  const { clocks } = await ask(lead, "listClocks");
  const { url } = await ask(lead, "newClockLink", { id: clocks[0].id });

  const wall = await as(browser, "");
  await wall.goto(new URL(url).pathname);
  await expect(wall.getByRole("button")).toContainText(["Hana", "Paul", "Sofia"]);
  // The first time: the birthday, then a PIN of one's own.
  await wall.getByRole("button", { name: "Paul" }).click();
  await type(wall, "0101");
  await expect(wall.getByRole("alert")).toBeVisible();
  await type(wall, "1403");
  await expect(wall.getByRole("heading", { name: "Wähl deine PIN." })).toBeVisible();
  await type(wall, "2580");
  await expect(wall.getByRole("heading", { name: "Und noch einmal." })).toBeVisible();
  await type(wall, "2580");
  await wall.getByRole("button", { name: "Los geht’s" }).click();
  await expect(wall.getByRole("heading", { name: "Schön, dass du da bist, Paul." })).toBeVisible();
  // It is everyone's again by itself.
  await expect(wall.getByRole("button", { name: "Hana" })).toBeVisible({ timeout: 9_000 });

  await wall.context().setOffline(true);
  await wall.getByRole("button", { name: "Paul" }).click();
  await type(wall, "2580");
  await wall.getByRole("button", { name: "Pause" }).click();
  await expect(wall.getByRole("heading", { name: /^Gemerkt/ })).toBeVisible();
  await wall.getByRole("button", { name: "Zurück" }).click();
  await expect(wall.getByText("Gerade kein Netz.")).toBeVisible();
  await wall.context().setOffline(false);
  await expect(wall.getByText(/ohne Netz|kein Netz/)).toHaveCount(0);
  const paul = await as(browser, "paul.winter");
  const { day } = await ask(paul, "getToday");
  expect([day.work.length, !!day.running]).toEqual([1, false]);

  // Closed with one press: the tablet shows nothing any more.
  await lead.getByRole("button", { name: "Uhr schließen" }).click();
  await wall.reload();
  await expect(wall.getByText("Diese Uhr gibt es nicht mehr.")).toBeVisible();
});

test("an hours account adds up to what one sees, and is put right with a reason", async ({ browser }) => {
  const p = await as(browser, "rita.sommer");
  await p.goto("/time");
  await p.getByRole("button", { name: /^Lena Vogt/ }).click();
  const sheet = p.getByRole("dialog", { name: "Zeitkonto von Lena" });
  const months = sheet.locator("button.m");
  await expect(months.first()).toBeVisible();
  const total = async () => min((await sheet.locator(".big").textContent())!);
  const parts = async () => (await Promise.all([sheet.locator(".before b"), ...(await months.all()).map((m) => m.locator("b"))].map(async (x) => min((await x.textContent())!)))).reduce((a, n) => a + n, 0);
  const before = await total();
  expect(await parts()).toBe(before);
  await sheet.getByRole("button", { name: "Richtigstellen" }).click();
  await sheet.getByLabel("Stunden", { exact: true }).fill("1,5");
  await sheet.getByRole("radio", { name: "Weg" }).click();
  await sheet.getByLabel(/^Warum/).fill("Am Montag war früher Schluss.");
  await sheet.getByRole("button", { name: "Richtigstellen" }).click();
  await expect(sheet.getByText("Am Montag war früher Schluss.")).toBeVisible();
  expect([await total(), await parts()]).toEqual([before - 90, before - 90]);
  const lena = await as(browser, "lena.vogt", 390);
  await lena.goto("/time?account=1");
  await expect(lena.getByRole("dialog").getByText("Richtiggestellt von Rita")).toBeVisible();
});

test("a day someone else changed says so, and waits for a look", async ({ browser }) => {
  const p = await as(browser, "tom.brandt", 390);
  await p.goto("/");
  const card = p.locator("article", { hasText: "Lena hat deinen Tag geändert" });
  await expect(card.getByText(/Du hattest .* Jetzt steht dort/)).toBeVisible();
  await card.getByRole("button", { name: "Ändern" }).click();
  await expect(p.getByRole("dialog").getByText("Lena Vogt hat diesen Tag geändert.")).toBeVisible();
  await p.goto("/");
  await card.getByRole("button", { name: "Passt so" }).click();
  await expect(card).toHaveCount(0);
});
