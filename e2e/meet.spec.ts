// A date for an interview, from the first press to the one that holds: the
// lead sends, the applicant picks over the link, and nobody writes a mail.
import { expect, test } from "./as";

test("times go out with one press, the applicant picks one, and none that fits brings new ones", async ({ as }) => {
  const p = await as("lena.vogt"), guest = await as("", 390);
  await p.goto("/jobs");
  await p.getByRole("link", { name: /^Bäcker/ }).first().click();
  await p.getByRole("link", { name: /Leon Fischer/ }).click();
  await p.getByRole("button", { name: "Kennenlernen" }).click();
  const sheet = p.getByRole("dialog"), times = sheet.getByRole("group", { name: "Diese Zeiten schlage ich vor" }).getByRole("button");
  await expect(times).toHaveCount(4);
  await times.last().click();
  await sheet.getByRole("button", { name: "3 Zeiten schicken" }).click();
  await expect(p.getByText("Leon sucht sich eine Zeit aus")).toBeVisible();

  const id = p.url().split("/").pop()!;
  const { url } = await (await p.request.post("/api/getInterviewLink", { data: { id } })).json();
  await guest.goto(new URL(url).pathname);
  await expect(guest.getByRole("heading", { name: "Wann passt es dir, Leon?" })).toBeVisible();
  const pick = guest.locator(".times button");
  await expect(pick).toHaveCount(3);
  const when = await pick.nth(1).locator("b").last().textContent();
  await pick.nth(1).click();
  await expect(guest.getByText("Dein Termin steht, Leon.")).toBeVisible();
  const [entry] = await Promise.all([guest.waitForEvent("download"), guest.getByRole("link", { name: "In den Kalender" }).click()]);
  expect(entry.suggestedFilename()).toBe("termin.ics");
  await expect(p.getByText(new RegExp(`Gespräch: .+, ${when}`))).toBeVisible();

  // It does not work after all: Leon says what would, and the app has looked already.
  await guest.getByText("Keine passt mir").click();
  await guest.getByRole("radio", { name: "Nach 17 Uhr" }).check();
  await guest.getByRole("button", { name: "Abschicken" }).click();
  await expect(guest.getByRole("heading", { name: "Danke, wir suchen neue Zeiten" })).toBeVisible();
  await p.goto("/");
  await p.getByRole("button", { name: /Leon Fischer passt keine der Zeiten/ }).or(p.getByRole("heading", { name: /Leon Fischer passt keine/ })).first().click();
  await p.getByRole("button", { name: "Neue Zeiten ansehen" }).click();
  await expect(sheet.getByText("Leon wünscht sich: nach 17 Uhr")).toBeVisible();
  await sheet.getByRole("button", { name: "4 Zeiten schicken" }).click();
  await expect(p.getByText("Leon sucht sich eine Zeit aus")).toBeVisible();
  await guest.reload();
  await expect(pick.first()).toContainText(/1[789]:/);
});
