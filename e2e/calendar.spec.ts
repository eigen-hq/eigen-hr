// One's own shifts on the phone. Every walk holds on any day of the year,
// weekends and holidays too.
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
