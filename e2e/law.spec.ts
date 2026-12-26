// Closing days, leave at its edges and terms that hold, walked as the people
// who meet them. Every date is counted from today.
import { expect, test } from "./as";
import type { Page } from "@playwright/test";

/** The third Tuesday some months from now: never a public holiday in Berlin. */
function tuesday(months: number): string {
  const n = new Date(), first = new Date(n.getFullYear(), n.getMonth() + months, 1);
  return String(15 + ((9 - first.getDay()) % 7));
}
const months = (p: Page, n: number) => p.getByRole("dialog").getByRole("group", { name: "Monat" }).getByRole("button").nth(n).click();
const pick = (p: Page, day: string) => p.getByRole("dialog").getByRole("group", { name: "Tage" }).getByText(day, { exact: true }).click();

test("closing days: what they cost before the yes, on everyone's page after it, and gone again", async ({ as }) => {
  const rita = await as("rita.sommer"), day = tuesday(6);
  await rita.goto("/team");
  await rita.getByRole("button", { name: "Noch welche eintragen" }).click();
  const sheet = rita.getByRole("dialog");
  await months(rita, 6);
  await pick(rita, day);
  await expect(sheet.getByText(/^1\d Menschen haben frei/)).toBeVisible();
  await sheet.getByRole("button", { name: "Büro" }).click();
  await expect(sheet.getByText(/^3 Menschen haben frei/)).toBeVisible();
  await sheet.getByRole("button", { name: "Alle", exact: true }).click();
  await sheet.getByLabel("Wie nennt ihr es?").fill("Inventur");
  await sheet.getByRole("button", { name: "Eintragen und allen schreiben" }).click();
  await expect(rita.getByText("Eingetragen. Alle bekommen eine Mail.")).toBeVisible();
  const ali = await as("ali.demir", 390);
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

test("a move is agreed on at once, and a leave can be given back in part", async ({ as }) => {
  const oskar = await as("oskar.lind", 390);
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

  const lena = await as("lena.vogt", 390);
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

test("a lead names who answers while they are away", async ({ as }) => {
  const p = await as("yusuf.arslan");
  await p.goto("/leave");
  await expect(p.getByText(/gehen Fragen aus deinem Team an Jonas Reuter\. Eine Vertretung ist nicht festgelegt/)).toBeVisible();
  await p.getByLabel("Jemand anderes übernimmt").selectOption({ label: "Tom Brandt" });
  await expect(p.getByText(/gehen Fragen aus deinem Team an Tom Brandt\./)).toBeVisible();

  // He leaves: who leads his team afterwards is asked at once, with a name.
  const rita = await as("rita.sommer", 390);
  const { people } = await (await rita.request.post("/api/listStaff", { data: {} })).json();
  const yusuf = people.find((x: { name: string }) => x.name === "Yusuf Arslan").id;
  await rita.request.post("/api/endJob", { data: { person: yusuf, last: new Date(Date.now() + 40 * 864e5).toISOString().slice(0, 10) } });
  await rita.goto(`/people/${yusuf}`);
  await rita.getByRole("button", { name: "Festlegen", exact: true }).click();
  await expect(rita.getByLabel("Neue Leitung").locator("option:checked")).toHaveText("Jonas Reuter");
  await rita.getByLabel("Neue Leitung").selectOption({ label: "Sofia Marino" });
  await rita.getByRole("button", { name: "So eintragen" }).click();
  await expect(rita.getByText(/leitet Sofia Marino das Team\./)).toBeVisible();
  await expect(rita.getByRole("button", { name: "Festlegen, wer das Team danach leitet: doch nicht erledigt" })).toBeVisible();
});

test("a fixed term that would not hold is mended with one press before it is entered", async ({ as }) => {
  const p = await as("rita.sommer");
  const { people } = await (await p.request.post("/api/listStaff", { data: {} })).json();
  await p.goto(`/people/${people.find((x: { name: string }) => x.name === "Nele Friedrich").id}/terms`);
  const sheet = p.getByRole("dialog");
  await sheet.getByText(/^Unbefristet, /).click();
  await sheet.getByLabel("Vertrag").selectOption("fixed");
  await sheet.getByLabel("Endet am").fill(`${new Date().getFullYear() + 4}-01-31`);
  await expect(sheet.getByText("Das sind mehr als zwei Jahre")).toBeVisible();
  await sheet.getByRole("button", { name: /^Bis .* befristen$/ }).click();
  await expect(sheet.getByText("Das sind mehr als zwei Jahre")).toHaveCount(0);
  await expect(sheet.getByText(/^Die Probezeit geht bis/)).toBeVisible();
});

test("somebody who left asks to be deleted: what nobody needs goes, the law keeps the rest and says until when", async ({ as }) => {
  const rita = await as("rita.sommer");
  await rita.goto("/people");
  await rita.getByText("Eine Person war früher hier").click();
  await rita.getByRole("button", { name: "Uwe Lorenz" }).click();
  await expect(rita.getByRole("heading", { level: 1, name: "Uwe Lorenz" })).toBeVisible();
  await rita.getByRole("button", { name: "Mehr", exact: true }).click();
  await rita.getByRole("menuitem", { name: "Auf Wunsch löschen" }).click();
  const sheet = rita.getByRole("dialog", { name: "Daten von Uwe Lorenz löschen" });
  await expect(sheet.getByText("Anschrift, Telefon und private Mail")).toBeVisible();
  await expect(sheet.getByText("So lange kann das Finanzamt den Lohn prüfen", { exact: false })).toBeVisible();
  await sheet.getByRole("button", { name: "Abmahnung wegen Verspätung: behalten" }).click();
  await expect(sheet.getByRole("switch", { name: "Uwe per Mail antworten" })).toBeChecked();
  await sheet.getByRole("switch", { name: "Uwe per Mail antworten" }).click();
  await sheet.getByRole("button", { name: "Für immer löschen" }).click();
  await expect(sheet).toHaveCount(0);
  await expect(rita.getByText("Alte Gasse 2")).toHaveCount(0);
  await expect(rita.getByText("Glückwunsch zu fünf Jahren")).toHaveCount(0);
  await expect(rita.getByText("Abmahnung wegen Verspätung")).toBeVisible();
  await expect(rita.getByText("Arbeitsvertrag").first()).toBeVisible();
});

test("everyone reads on which day their file was opened, and only who looks after people reads by whom", async ({ as }) => {
  const rita = await as("rita.sommer"), ali = await as("ali.demir", 390);
  await ali.goto("/me");
  const own = (await ali.request.post("/api/getPerson", { data: {} })).json() as Promise<{ person: { id: string } }>;
  const look = async () => {
    await ali.getByRole("button", { name: "Mehr", exact: true }).click();
    await ali.getByRole("menuitem", { name: "Wer meine Akte geöffnet hat" }).click();
    return ali.getByRole("dialog", { name: "Wer deine Akte geöffnet hat" });
  };
  await expect((await look()).getByText("Im letzten Jahr hat niemand hineingesehen.")).toBeVisible();
  await rita.goto(`/people/${(await own).person.id}`);
  await rita.getByText("Was in dieser Akte passiert ist").click();
  await rita.getByRole("button", { name: "Wer hineingesehen hat" }).click();
  await expect(rita.getByRole("dialog").getByText("Rita Sommer: Akte")).toBeVisible();
  await ali.reload();
  const sheet = await look();
  await expect(sheet.getByRole("listitem")).toHaveCount(1);
  await expect(sheet.getByText("Rita")).toHaveCount(0);
});
