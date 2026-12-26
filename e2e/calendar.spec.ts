// When do I work, and where: one's own shifts on the phone, and who works from
// home. Every walk holds on any day of the year, weekends and holidays too.
import type { Page } from "@playwright/test";
import { expect, test } from "./as";

/** The address as it lies on the clipboard, for a phone that is signed in nowhere. */
const copied = async (p: Page) => {
  await p.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await card(p).getByRole("button", { name: "Adresse kopieren" }).click();
  await expect(card(p).getByRole("button", { name: "Kopiert" })).toBeVisible();
  return p.evaluate(() => navigator.clipboard.readText());
};
const card = (p: Page) => p.locator("#calendar");
/** What the button does, without the browser's own question which program opens the calendar: that lies over the page. */
const start = async (p: Page) => {
  await expect(card(p).getByRole("button", { name: "Zum Kalender hinzufügen" })).toBeVisible();
  await p.request.post("/api/getCalendarAddress", { data: { create: true } });
  await p.reload();
};

test("somebody has their shifts on the phone, gets a new address, and switches it off", async ({ as, playwright }) => {
  const phone = await playwright.request.newContext();
  const p = await as("mia.novak", 390);
  await p.goto("/plan");
  await p.getByRole("link", { name: "In deinen Kalender" }).click();
  await expect(card(p).getByText("Deine Schichten und freien Tage. Warum du frei hast oder dass du krank bist, steht nie darin.", { exact: false })).toBeVisible();
  await expect(p.getByRole("switch", { name: "Auch wer im Team frei hat" })).toHaveCount(0); // she leads nobody
  await start(p);
  const one = await copied(p), got = await phone.get(one);
  expect(got.headers()["content-type"]).toContain("text/calendar");
  expect(await got.text()).toContain("SUMMARY:Schicht Backstube");
  expect((await phone.get(one, { headers: { "If-None-Match": got.headers().etag! } })).status()).toBe(304);

  await card(p).getByRole("button", { name: "Neue Adresse" }).click();
  await card(p).getByRole("button", { name: "Neue Adresse holen" }).click();
  await expect(card(p).getByRole("button", { name: "Adresse kopieren" })).toBeVisible();
  const two = await copied(p);
  expect(two).not.toBe(one);
  expect([(await phone.get(one)).status(), (await phone.get(two)).status()]).toEqual([404, 200]);

  await card(p).getByRole("button", { name: "Abschalten" }).click();
  await card(p).getByRole("button", { name: "Abschalten" }).click();
  await expect(card(p).getByRole("button", { name: "Zum Kalender hinzufügen" })).toBeVisible();
  expect((await phone.get(two)).status()).toBe(404);
});

test("a lead takes along who of the team is off, and never who is ill", async ({ as, playwright }) => {
  const p = await as("sofia.marino");
  await p.goto("/settings#calendar");
  const team = p.getByRole("switch", { name: "Auch wer im Team frei hat" });
  await team.click();
  await expect(team).toBeChecked();
  await start(p);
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
  await expect(oskar.getByRole("heading", { name: "Dein Urlaub und deine Zeit" })).toBeVisible();
  await expect(oskar.getByText("zu Hause")).toHaveCount(0);
  await oskar.getByRole("button", { name: "Frag, erzähl oder such etwas" }).click();
  const ask = oskar.getByRole("textbox").last();
  await ask.fill("Montags und freitags arbeite ich zu Hause");
  await ask.press("Enter");
  await expect(oskar.getByText("Gemerkt: montags und freitags arbeitest du zu Hause.", { exact: false })).toBeVisible();
  await oskar.goto("/team");
  await expect(oskar.getByRole("button", { name: "Deine Tage" })).toBeVisible();
  // On a day to work it is one press; a holiday has no such line.
  await oskar.goto("/");
  await expect(oskar.getByRole("heading", { name: "Dein Urlaub und deine Zeit" })).toBeVisible();
  const home = oskar.getByRole("radio", { name: "zu Hause" });
  if (await home.isVisible()) {
    const to = (await home.isChecked()) ? "vor Ort" : "zu Hause";
    await oskar.getByRole("radio", { name: to }).click();
    await oskar.reload();
    await expect(oskar.getByRole("radio", { name: to })).toBeChecked();
  }
});
