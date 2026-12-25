// When do I work, and where: one's own shifts on the phone, and who works from
// home. Every walk holds on any day of the year, weekends and holidays too.
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { expect, test } from "./as";

const fair = async (page: Page) => expect((await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.target}`)).toEqual([]);
/** The address as it lies on the clipboard, for a phone that is signed in nowhere. */
const copied = async (p: Page) => {
  await p.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await p.getByRole("dialog").getByRole("button", { name: "Kopieren" }).click();
  await expect(p.getByText("Die Adresse ist kopiert.")).toBeVisible();
  return p.evaluate(() => navigator.clipboard.readText());
};

test("somebody has their shifts on the phone, gets a new address, and switches it off", async ({ as, playwright }) => {
  const phone = await playwright.request.newContext();
  const p = await as("mia.novak", 390);
  await p.goto("/plan");
  await p.getByRole("button", { name: "In deinen Kalender" }).click();
  const sheet = p.getByRole("dialog", { name: "In deinen Kalender" });
  await expect(sheet.getByText("Wer sie hat, sieht, wann du arbeitest und wann du frei hast.", { exact: false })).toBeVisible();
  await expect(sheet.getByRole("switch")).toHaveCount(0); // she leads nobody
  await sheet.getByRole("button", { name: "Einschalten" }).click();
  await expect(sheet.getByRole("img", { name: "Code mit deiner Adresse" })).toBeVisible();
  await fair(p);
  const one = await copied(p);
  const got = await phone.get(one);
  expect(got.headers()["content-type"]).toContain("text/calendar");
  expect(await got.text()).toContain("SUMMARY:Schicht Backstube");
  expect((await phone.get(one, { headers: { "If-None-Match": got.headers().etag! } })).status()).toBe(304);

  await sheet.getByRole("button", { name: "Fertig" }).click();
  await p.goto("/leave?calendar=1");
  await expect(sheet.getByText("Dein Kalender läuft")).toBeVisible();
  await sheet.getByRole("button", { name: "Neue Adresse" }).click();
  const two = await copied(p);
  expect(two).not.toBe(one);
  expect([(await phone.get(one)).status(), (await phone.get(two)).status()]).toEqual([404, 200]);

  await sheet.getByRole("button", { name: "Fertig" }).click();
  await p.getByRole("button", { name: "In deinen Kalender" }).click();
  await sheet.getByRole("button", { name: "Ausschalten" }).click();
  await expect(sheet).toHaveCount(0);
  expect((await phone.get(two)).status()).toBe(404);
});

test("a lead takes along who of the team is off, and never who is ill", async ({ as, playwright }) => {
  const p = await as("sofia.marino");
  await p.goto("/leave?calendar=1");
  const sheet = p.getByRole("dialog", { name: "In deinen Kalender" });
  await sheet.getByRole("switch", { name: "Auch wer im Team frei hat" }).click();
  await sheet.getByRole("button", { name: "Einschalten" }).click();
  const feed = await (await (await playwright.request.newContext()).get(await copied(p))).text();
  expect(feed).toContain("SUMMARY:Paul: Frei");
  expect(feed).not.toMatch(/Hana|[Kk]rank/); // Hana is ill today
});

test("who works from home says it once, and it stands in the calendar, not as away", async ({ as }) => {
  const rita = await as("rita.sommer");
  await rita.goto("/team");
  await rita.getByRole("button", { name: "Deine Tage" }).click();
  const sheet = rita.getByRole("dialog", { name: "Wann arbeitest du zu Hause?" });
  const week = sheet.getByRole("button", { name: /^Jeden/ });
  await expect(week).toHaveCount(5);
  await fair(rita);
  for (const day of await week.all()) {
    if ((await day.getAttribute("aria-pressed")) === "false") await day.click();
    await expect(day).toHaveAttribute("aria-pressed", "true");
  }
  await sheet.getByRole("button", { name: "Fertig" }).click();
  // Five weeks are on the page. Holidays and her own leave take some of the days.
  const jonas = await as("jonas.reuter", 390);
  await jonas.goto("/team");
  await expect(jonas.locator(".line", { hasText: "Rita Sommer" }).getByRole("img", { name: /^Zu Hause am/ }).nth(9)).toBeAttached();
});

test("where nobody works from home nothing of it shows, until one says so", async ({ as }) => {
  const oskar = await as("oskar.lind", 390);
  await oskar.goto("/");
  await expect(oskar.getByRole("heading", { name: "Dein Tag" })).toBeVisible();
  await expect(oskar.getByText("zu Hause")).toHaveCount(0);
  const ask = oskar.getByRole("textbox").last();
  await ask.fill("Montags und freitags arbeite ich zu Hause");
  await ask.press("Enter");
  await expect(oskar.getByText("Gemerkt: montags und freitags arbeitest du zu Hause.", { exact: false })).toBeVisible();
  await oskar.goto("/team");
  await expect(oskar.getByRole("button", { name: "Deine Tage" })).toBeVisible();
  // On a day to work it is one press; a holiday has no such line.
  await oskar.goto("/");
  await expect(oskar.getByRole("heading", { name: "Dein Tag" })).toBeVisible();
  const home = oskar.getByRole("radio", { name: "zu Hause" });
  if (await home.isVisible()) {
    const to = (await home.isChecked()) ? "vor Ort" : "zu Hause";
    await oskar.getByRole("radio", { name: to }).click();
    await oskar.reload();
    await expect(oskar.getByRole("radio", { name: to })).toBeChecked();
  }
});
