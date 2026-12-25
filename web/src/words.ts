// The words of this app, each once: kinds of time off, contracts, steps.
// The program says the same ones in mails and in the talk.
import { at, day, lang, num, shortDay, t, type T } from "@cell/app";
type Snag = { code: string; left?: number; who?: string[]; day?: string };

/** The n-th word of the address one is at, from 0: 1 is p_7 in /people/p_7. */
export const part = (n: number) => decodeURIComponent(at.path.split("/")[n + 1] ?? "");

/** A length of time: 7:30 h. */
export const hours = (min: number) => `${min < 0 ? "−" : ""}${Math.floor(Math.abs(min) / 60)}:${String(Math.abs(min) % 60).padStart(2, "0")} h`;
/** The same with its sign: how the account stands. */
export const account = (min: number) => (min > 0 ? "+" : "") + hours(min);
/** A time of day: 8:00. */
export const clock = (min: number) => `${Math.floor(min / 60) % 24}:${String(min % 60).padStart(2, "0")}`;
/** For a time field, and back. */
export const field = (min: number) => clock(min).padStart(5, "0");
export const minutes = (v: string) => (/^\d\d:\d\d/.test(v) ? +v.slice(0, 2) * 60 + +v.slice(3, 5) : NaN);
export const days = (n: number) => (n === 1 ? t("1 Tag", "1 day") : n === 0.5 ? t("ein halber Tag", "half a day") : `${num(n)} ${t("Tage", "days")}`);
export const count = (n: number, one: T, many: T) => `${num(n)} ${(n === 1 ? one : many)[lang]}`;

/** 3. bis 7. Februar. */
export function span(first: string, last?: string): string {
  if (!last || last === first) return day(first);
  if (first.slice(0, 7) === last.slice(0, 7)) return lang === "de" ? `${+first.slice(8)}. bis ${full(last)}` : `${+first.slice(8)} to ${full(last)}`;
  return `${shortDay(first)} ${t("bis", "to")} ${full(last)}`;
}
/** Which year is said only where one would wonder: next February needs none in December. */
const plain = (d: string) => d.slice(0, 4) === iso(new Date()).slice(0, 4) || (between(iso(new Date()), d) > -60 && between(iso(new Date()), d) < 200);
const full = (d: string) => new Intl.DateTimeFormat(lang === "de" ? "de-DE" : "en-GB", { day: "numeric", month: "long", timeZone: "UTC", ...(plain(d) ? {} : { year: "numeric" }) }).format(new Date(d + "T12:00:00Z"));
export const longDay = full;

// Days as the server writes them, counted without a clock in the way.
export const iso = (d: Date) => new Date(d.getTime() - d.getTimezoneOffset() * 60e3).toISOString().slice(0, 10);
export const add = (d: string, n: number) => new Date(Date.parse(d + "T12:00:00Z") + n * 864e5).toISOString().slice(0, 10);
export const addMonths = (d: string, n: number) => {
  const m = new Date(Date.UTC(+d.slice(0, 4), +d.slice(5, 7) - 1 + n, 1)), last = new Date(Date.UTC(m.getUTCFullYear(), m.getUTCMonth() + 1, 0)).getUTCDate();
  return `${m.toISOString().slice(0, 8)}${String(Math.min(+d.slice(8), last)).padStart(2, "0")}`;
};
export const weekday = (d: string) => new Date(d + "T12:00:00Z").getUTCDay();
export const monday = (d: string) => add(d, -((weekday(d) + 6) % 7));
export const between = (a: string, b: string) => Math.round((Date.parse(b + "T12:00:00Z") - Date.parse(a + "T12:00:00Z")) / 864e5);
const wd = (o: "short" | "long" | "narrow") => new Intl.DateTimeFormat(lang === "de" ? "de-DE" : "en-GB", { weekday: o, timeZone: "UTC" });
export const dayName = (d: string, o: "short" | "long" | "narrow" = "long") => wd(o).format(new Date(d + "T12:00:00Z"));
export const monthName = (d: string, o: "short" | "long" = "long") => new Intl.DateTimeFormat(lang === "de" ? "de-DE" : "en-GB", { month: o, timeZone: "UTC" }).format(new Date(d.slice(0, 7) + "-15T12:00:00Z"));
/** The Monday-first letters of a week. */
export const week = [1, 2, 3, 4, 5, 6, 0];
export const weekLetters = week.map((n) => wd("short").format(new Date(Date.UTC(2024, 0, 7 + n, 12))));

export const kinds: Record<string, T> = {
  leave: { de: "Urlaub", en: "Leave" },
  sick: { de: "Krank", en: "Sick" },
  child: { de: "Kind krank", en: "Sick child" },
  special: { de: "Sonderurlaub", en: "Special leave" },
  unpaid: { de: "Unbezahlt frei", en: "Unpaid leave" },
  comp: { de: "Überstunden abbauen", en: "Time in lieu" },
  training: { de: "Weiterbildung", en: "Training" },
  education: { de: "Bildungszeit", en: "Education leave" },
  parental: { de: "Elternzeit", en: "Parental leave" },
  maternity: { de: "Mutterschutz", en: "Maternity leave" },
  care: { de: "Pflege", en: "Care for a relative" },
  rest: { de: "Zu Hause", en: "At home" },
};
export const kind = (k?: string) => (k && kinds[k] ? kinds[k][lang] : t("Nicht da", "Away"));
/** What the company gives paid days off for, beside its own ones. */
export const occasions: Record<string, T> = {
  wedding: { de: "Eigene Hochzeit", en: "Your own wedding" },
  birth: { de: "Geburt eines Kindes", en: "Birth of a child" },
  death: { de: "Todesfall in der Familie", en: "A death in the family" },
  move: { de: "Umzug", en: "Moving house" },
};
export const occasion = (o: { id: string; name?: string }) => o.name || (occasions[o.id] ? occasions[o.id]![lang] : o.id);
/** A time off in a word. */
export const off = (a: { kind: string; closing?: string; note?: string; course?: { title?: string } }) => (a.closing ? a.note || t("Betriebsferien", "Closing days") : a.course?.title ? t(`Kurs: ${a.course.title}`, `Course: ${a.course.title}`) : kind(a.kind));
/** Half a day says which one, everything else how long it is. */
export const howLong = (a: { days: number; part?: string; half?: boolean }) =>
  a.part === "morning" ? t("vormittags", "in the morning") : a.part === "afternoon" ? t("nachmittags", "in the afternoon") : a.half ? t("ein halber Tag", "half a day") : a.days ? days(a.days) : "";

export const contracts: Record<string, T> = {
  open: { de: "Unbefristet", en: "Open ended" },
  fixed: { de: "Befristet", en: "Fixed term" },
  mini: { de: "Minijob", en: "Mini job" },
  student: { de: "Werkstudium", en: "Working student" },
  trainee: { de: "Ausbildung", en: "Apprenticeship" },
  intern: { de: "Praktikum", en: "Internship" },
};
export const papers: Record<string, T> = {
  contract: { de: "Vertrag", en: "Contract" },
  change: { de: "Änderung", en: "Change" },
  raise: { de: "Brief", en: "Letter" },
  certificate: { de: "Nachweis", en: "Certificate" },
  reference: { de: "Zeugnis", en: "Reference" },
  notice: { de: "Kündigung", en: "Notice" },
  letter: { de: "Brief", en: "Letter" },
  office: { de: "Brief an die Behörde", en: "Letter to the authority" },
  other: { de: "Sonstiges", en: "Other" },
};
export const steps: Record<string, T> = {
  "in/contract": { de: "Vertrag schicken", en: "Send the contract" },
  "in/facts": { de: "Angaben für das Gehalt eintragen", en: "Enter what the pay needs" },
  "in/payroll": { de: "Bei der Lohnabrechnung anmelden", en: "Register with the payroll" },
  "in/account": { de: "Konto anlegen", en: "Create the account" },
  "in/computer": { de: "Computer vorbereiten", en: "Prepare a computer" },
  "in/firstday": { de: "Den ersten Tag planen", en: "Plan the first day" },
  "in/chamber": { de: "Ausbildung bei der Kammer eintragen lassen", en: "Register the apprenticeship with the chamber" },
  "in/health": { de: "Ärztliche Bescheinigung zeigen lassen", en: "Ask for the doctor's certificate" },
  "in/hello": { de: "Dem Team Bescheid sagen", en: "Tell the team" },
  "in/atonce": { de: "Vor der ersten Stunde anmelden", en: "Register before the first hour" },
  "in/things": { de: "Schlüssel und Kleidung ausgeben", en: "Hand out keys and clothes" },
  "in/trial": { de: "Über die Probezeit sprechen", en: "Talk about the trial period" },
  "out/notice": { de: "Kündigung oder Vereinbarung ablegen", en: "File the notice or agreement" },
  "out/leave": { de: "Resturlaub planen", en: "Plan the leave that is left" },
  "out/account": { de: "Konto zum letzten Tag schließen", en: "Close the account on the last day" },
  "out/handover": { de: "Aufgaben übergeben", en: "Hand over the work" },
  "out/reference": { de: "Zeugnis schreiben", en: "Write the reference" },
  "out/computer": { de: "Computer und Schlüssel zurücknehmen", en: "Take back computer and keys" },
  "out/permit": { de: "Der Ausländerbehörde Bescheid geben", en: "Tell the immigration office" },
  "out/payroll": { de: "Bei der Lohnabrechnung abmelden", en: "Sign off with the payroll" },
  "family/authority": { de: "Der Behörde Bescheid sagen", en: "Tell the authority" },
  "family/place": { de: "Arbeitsplatz prüfen, Gespräch anbieten", en: "Check the workplace, offer a talk" },
  "family/payroll": { de: "Dem Lohnbüro den Mutterschutz melden", en: "Tell the payroll office of the protection" },
  "family/born": { de: "Dem Lohnbüro die Geburt melden", en: "Tell the payroll office of the birth" },
  "family/cover": { de: "Vertretung planen", en: "Plan who stands in" },
  "family/return": { de: "Über die Rückkehr sprechen", en: "Talk about coming back" },
  "family/first": { de: "Den ersten Tag zurück planen", en: "Plan the first day back" },
};
const holidays: Record<string, string> = {
  Neujahr: "New Year's Day", "Heilige Drei Könige": "Epiphany", Frauentag: "Women's Day", Karfreitag: "Good Friday", Ostersonntag: "Easter Sunday", Ostermontag: "Easter Monday", "Tag der Arbeit": "Labour Day", "Christi Himmelfahrt": "Ascension Day", Pfingstsonntag: "Whit Sunday",
  Pfingstmontag: "Whit Monday", Fronleichnam: "Corpus Christi", "Mariä Himmelfahrt": "Assumption Day", Weltkindertag: "Children's Day", "Tag der Deutschen Einheit": "German Unity Day", Reformationstag: "Reformation Day", Allerheiligen: "All Saints' Day", "Buß- und Bettag": "Day of Repentance and Prayer",
  "Erster Weihnachtstag": "Christmas Day", "Zweiter Weihnachtstag": "Boxing Day",
};
/** A public holiday, or a day of the company's own under the name it gave it. */
export const holiday = (name = "") => (lang === "en" ? (holidays[name] ?? name) : name);
export const missing: Record<string, T> = {
  start: { de: "erster Tag", en: "first day" },
  terms: { de: "Stunden und Gehalt", en: "hours and pay" },
  title: { de: "Aufgabe", en: "job title" },
  address: { de: "Anschrift", en: "address" },
  born: { de: "Geburtstag", en: "date of birth" },
  pay: { de: "Gehalt", en: "pay" },
  until: { de: "letzter Tag der Ausbildung", en: "last day of the apprenticeship" },
  iban: { de: "Bankverbindung", en: "bank account" },
  taxId: { de: "Steuernummer", en: "tax number" },
  socialNo: { de: "Sozialversicherungsnummer", en: "social security number" },
  insurer: { de: "Krankenkasse", en: "health insurance" },
};
export const regions: [string, string][] = [
  ["BW", "Baden-Württemberg"], ["BY", "Bayern"], ["BE", "Berlin"], ["BB", "Brandenburg"], ["HB", "Bremen"], ["HH", "Hamburg"], ["HE", "Hessen"], ["MV", "Mecklenburg-Vorpommern"],
  ["NI", "Niedersachsen"], ["NW", "Nordrhein-Westfalen"], ["RP", "Rheinland-Pfalz"], ["SL", "Saarland"], ["SN", "Sachsen"], ["ST", "Sachsen-Anhalt"], ["SH", "Schleswig-Holstein"], ["TH", "Thüringen"],
];

const names = (l: string[] = []) => new Intl.ListFormat(lang === "de" ? "de-DE" : "en-GB").format(l);
/** Why a wish waits for a person, in a sentence. */
export function snag(s: Snag): string {
  switch (s.code) {
    case "few-days":
      return (s.left ?? 0) > 0 ? t(`So viele Tage sind ${s.day?.slice(0, 4)} nicht mehr übrig, nur noch ${days(s.left ?? 0)}.`, `There are not that many days left in ${s.day?.slice(0, 4)}, only ${days(s.left ?? 0)}.`) : t(`Für ${s.day?.slice(0, 4)} ist kein Urlaub mehr übrig.`, `There is no leave left for ${s.day?.slice(0, 4)}.`);
    case "unsure":
      return t("Wie viel Urlaub dieses Jahr noch übrig ist, hat noch niemand eingetragen.", "Nobody has entered yet how much leave is left this year.");
    case "team":
      return s.who?.length ? t(`${names(s.who)} ${s.who.length === 1 ? "ist" : "sind"} dann auch weg.`, `${names(s.who)} ${s.who.length === 1 ? "is" : "are"} away then too.`) : t("Dann sind schon viele aus dem Team weg.", "Many of the team are away then already.");
    case "soon":
      return t("Das ist sehr kurzfristig.", "That is at very short notice.");
    default:
      return t("Darüber entscheidet bei euch immer ein Mensch.", "A person always decides on this here.");
  }
}
/** What a day breaks in the working time act, and what helps. */
export function finding(f: { code: string; is: number; must: number; until?: string }): string {
  switch (f.code) {
    case "too-long":
      return t(`${hours(f.is)} sind mehr als erlaubt. Nach ${hours(f.must)} ist Schluss.`, `${hours(f.is)} is more than allowed. The limit is ${hours(f.must)}.`);
    case "break-missing":
      return t(`Pause: ${f.is} Minuten. Bei dieser Länge müssen es ${f.must} sein.`, `Break: ${f.is} minutes. A day this long needs ${f.must}.`);
    case "no-break-long":
      return t("Mehr als sechs Stunden am Stück ohne Pause.", "More than six hours in one go without a break.");
    case "rest-short":
      return t(`Nur ${hours(f.is)} Ruhe seit dem letzten Feierabend. Elf Stunden müssen es sein.`, `Only ${hours(f.is)} of rest since the last day's end. It has to be eleven hours.`);
    case "sunday":
      return t(`Sonntagsarbeit. Dafür gehört ein freier Tag dazu, bis ${longDay(f.until ?? "")}.`, `Sunday work. A day off belongs to it, by ${longDay(f.until ?? "")}.`);
    case "holiday":
      return t(`Arbeit am Feiertag. Dafür gehört ein freier Tag dazu, bis ${longDay(f.until ?? "")}.`, `Work on a public holiday. A day off belongs to it, by ${longDay(f.until ?? "")}.`);
    case "night":
      return t("Unter 18 geht Arbeit nur zwischen 6 und 20 Uhr.", "Under 18, work is only possible between 6 am and 8 pm.");
    case "week-long":
      return t(`${hours(f.is)} in der Woche. Unter 18 sind höchstens ${hours(f.must)} erlaubt.`, `${hours(f.is)} in the week. Under 18 the limit is ${hours(f.must)}.`);
    case "six-days":
      return t("Der sechste Arbeitstag in dieser Woche. Unter 18 sind fünf erlaubt.", "The sixth working day this week. Under 18 five are allowed.");
    case "average-long":
      return t(`Im Schnitt der letzten 24 Wochen ${hours(f.is)} am Tag. Erlaubt sind acht Stunden.`, `${hours(f.is)} a day on average over the last 24 weeks. Eight hours are allowed.`);
    default:
      return t("Zwei Zeiten überschneiden sich.", "Two times overlap.");
  }
}
/** What an ad risks. */
export function adNote(n: { code: string; word?: string }): string {
  switch (n.code) {
    case "gender":
      return t(`Der Titel spricht nur eine Gruppe an. Mit „(m/w/d)“ dahinter ist er für alle.`, `The title speaks to one group only. With "(m/f/d)" after it, it is for everyone.`);
    case "age":
      return t(`„${n.word}“ kann ältere Menschen ausschließen, und das ist angreifbar.`, `“${n.word}” can shut out older people, and that can be challenged.`);
    case "native":
      return t(`„${n.word}“ kann als Benachteiligung nach Herkunft gelten. Besser: „sehr gutes Deutsch“.`, `“${n.word}” can count as discrimination by origin. Better: “very good German”.`);
    case "photo":
      return t(`Fotos und Familienstand darf man nicht verlangen („${n.word}“).`, `Photos and family status must not be asked for (“${n.word}”).`);
    case "history":
      return t(`„${n.word}“: Was jemand bisher verdient, geht euch nichts an. Danach zu fragen wird in der EU verboten. Nennt lieber, was ihr zahlt.`, `“${n.word}”: what someone earned so far is not your business. Asking for it is being banned in the EU. Say what you pay instead.`);
    case "range":
      return t(`„${n.word}“ sagt nicht, wie viel es höchstens ist. Mit einer Obergrenze weiß jeder, woran er ist.`, `The pay has no upper end. With one, everyone knows where they stand.`);
    case "wage":
      return t(`Das liegt unter dem Mindestlohn. Für diese Stunden sind es mindestens ${n.word}.`, `That is below the minimum wage. For these hours it is at least ${n.word}.`);
    case "hours":
      return t("Vollzeit oder Teilzeit? Mit den Stunden finden euch die Richtigen, auch bei Google.", "Full time or part time? With the hours the right people find you, on Google too.");
    case "address":
      return t("Straße, Postleitzahl und Ort fehlen. Nur damit zeigt Google die Stelle Leuten in der Nähe.", "Street, postcode and town are missing. Only with them does Google show the job to people nearby.");
    default:
      return t("Ohne Gehalt bewerben sich deutlich weniger, und vor dem ersten Gespräch sollte es ohnehin jeder kennen. Eine Spanne genügt.", "Far fewer people apply without the pay, and everyone should know it before the first interview anyway. A range is enough.");
  }
}

/** What somebody wrote, in the quote marks of the reader's language. */
export const quoted = (s: string) => t(`„${s}“`, `“${s}”`);
