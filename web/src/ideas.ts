// What the line at the bottom suggests to say: what fits the page first, then
// what fits the person. Only what is so here: a name stands in it when somebody
// of this company really starts.
import { first, t, type Me } from "@cell/app";
import type { Today } from "./api.ts";
import { addMonths, between, iso, longDay, monthName } from "./words.ts";

export function ideas(me: Me, page: string, today?: Pick<Today, "coming" | "waits">): string[] {
  const now = iso(new Date());
  const month = monthName(addMonths(now, 2));
  const next = today?.coming?.find((p) => p.day && between(now, p.day) >= 0 && between(now, p.day) < 40);
  const leave = t(`Ich möchte Anfang ${month} eine Woche frei`, `I would like a week off in early ${month}`);
  const late = t("Gestern war ich bis 17 Uhr da", "Yesterday I was here until 5 pm");
  const here: Record<string, string[]> = {
    time: [late],
    plan: [t("Wer kann am Freitag einspringen?", "Who can step in on Friday?")],
    leave: [leave],
    team: [t("Wer hat nächste Woche Urlaub?", "Who is off next week?")],
    jobs: [t("Schreib eine Stelle aus: Aushilfe am Wochenende", "Write a job ad: weekend help")],
    applicants: [t("Welche Fragen passen ins Gespräch?", "What should we ask in the interview?")],
    payroll: [t("Was fehlt noch für den Lohn?", "What is still missing for the payroll?")],
    proofs: [t("Welche Nachweise laufen bald ab?", "Which proofs run out soon?")],
  };
  const bare = today?.waits?.some((w) => w.id === "setup-people" && w.do?.page?.includes("list"));
  const always = me.more.hr
    ? [
        ...(bare ? [t("Leg die Akten aus der Liste vom Lohnbüro an", "Open the files from the payroll office's list")] : []),
        t("Wer hat nächste Woche Urlaub?", "Who is off next week?"),
        ...(next ? [t(`${first(next.name)} fängt am ${longDay(next.day!)} an, ist alles bereit?`, `${first(next.name)} starts on ${longDay(next.day!)}, is everything ready?`)] : []),
        t("Was fehlt noch für den Lohn?", "What is still missing for the payroll?"),
        t("Schreib eine Stelle aus: Aushilfe am Wochenende", "Write a job ad: weekend help"),
      ]
    : [
        ...(me.more.lead ? [t("Wer fehlt nächste Woche im Team?", "Who of the team is away next week?")] : []),
        t("Ich bin krank", "I am ill"),
        leave,
        late,
        t("Wie viel Urlaub habe ich noch?", "How much leave do I have left?"),
        t("Ich brauche eine Bescheinigung für meinen Vermieter", "I need a confirmation for my landlord"),
      ];
  return [...new Set([...(here[page] ?? []), ...always])];
}
