// The shift plan as people meet it: a lead sends it, somebody is ill and a
// colleague steps in, and somebody cannot make a day.
import { expect, test, type Browser, type Page } from "@playwright/test";

const errors: string[] = [];
async function as(browser: Browser, who: string, width = 1280): Promise<Page> {
  const c = await browser.newContext({ viewport: { width, height: width < 500 ? 844 : 900 } });
  await c.addCookies([{ name: "as", value: who, url: `http://localhost:${process.env.PORT ?? 8099}` }]);
  const p = await c.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && errors.push(m.text()));
  return p;
}
test.afterEach(() => expect(errors.splice(0)).toEqual([]));

test("the plan wrote itself: the lead changes a shift, sends it, and tells who has something new", async ({ browser }) => {
  const p = await as(browser, "lena.vogt");
  await p.goto("/plan");
  // This week and the next are out already, so the next draft lies behind them.
  const send = p.getByRole("button", { name: "Dem Team schicken" });
  await expect(p.getByRole("table")).toBeVisible();
  for (let i = 0; i < 3 && !(await send.isVisible()); i++) {
    const at = p.url();
    await p.getByRole("link", { name: "Woche danach" }).click();
    await expect.poll(() => p.url()).not.toBe(at);
    await p.waitForLoadState("networkidle");
  }
  // By keyboard: up from the first line, the shift belongs to nobody. Undo gives it back.
  const ali = p.getByRole("row", { name: /Ali Demir/ }).getByRole("button", { name: /^Ali Demir, / });
  const before = await ali.count();
  await ali.first().focus();
  await p.keyboard.press("Alt+ArrowUp");
  await expect(p.getByRole("row", { name: /Noch offen/ })).toBeVisible();
  await expect(p.getByRole("heading", { level: 1 })).toContainText("fehlt noch jemand");
  await p.getByText("Rückgängig").first().click();
  await expect(ali).toHaveCount(before);
  await send.click();
  await expect(p.getByText("Ist unterwegs. Jeder bekommt seine Schichten.")).toBeVisible();
  await expect(send).toHaveCount(0);
  // It is out: a change is kept to the lead until they tell.
  await p.getByRole("button", { name: /^Mia Novak, / }).first().click();
  await p.getByRole("dialog").getByRole("button", { name: "Streichen" }).click();
  await expect(p.getByText("Mia weiß noch nichts davon")).toBeVisible();
  await p.getByRole("button", { name: "Jetzt sagen" }).click();
  await expect(p.getByText("Mia weiß noch nichts davon")).toHaveCount(0);
});

test("somebody is ill: the lead asks who can, and the first yes has the shift", async ({ browser }) => {
  const p = await as(browser, "sofia.marino");
  await p.goto("/");
  await p.locator("article", { hasText: "Hana fehlt" }).getByRole("button", { name: "Paul fragen" }).click();
  await expect(p.getByText("Gefragt. Sobald jemand zusagt, steht es im Plan.")).toBeVisible();
  const paul = await as(browser, "paul.winter", 390);
  await paul.goto("/");
  await paul.getByRole("button", { name: /einspringen/ }).click();
  await paul.getByRole("button", { name: "Ja, ich komme" }).click();
  await expect(paul.getByText("Danke!", { exact: false }).first()).toBeVisible();
  await expect(p.locator("article", { hasText: "Hana fehlt" })).toHaveCount(0);
});

test("on a phone: a shift that does not work is offered, and times that never work are said once", async ({ browser }) => {
  const p = await as(browser, "klara.busch", 390);
  await p.goto("/plan");
  await p.getByRole("button", { name: /geht nicht$/ }).first().click();
  await p.getByRole("dialog").getByRole("button", { name: "Anderen anbieten" }).click();
  await expect(p.getByText("Angeboten. Bis jemand zusagt, bleibt es deine.")).toBeVisible();
  await p.getByRole("button", { name: /doch behalten/ }).click();
  await expect(p.getByText("Du behältst die Schicht.")).toBeVisible();
  await p.getByRole("button", { name: "Ändern" }).click();
  await p.getByRole("dialog").getByLabel("Dienstag", { exact: true }).selectOption({ label: "geht nicht ab" });
  await p.getByRole("dialog").getByRole("button", { name: "Merken" }).click();
  await expect(p.getByText("Dienstag nicht ab 14:00")).toBeVisible();
});
