// The words of this app, each once: kinds of time off, contracts, steps.
// The program says the same ones in mails and in the talk.
import { at, day, lang, num, shortDay, t, type T } from "@cell/app";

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
/** The day of a stamp for whoever reads: just after midnight the stamp, in UTC, still says the day before. */
export const dayOf = (at: string) => iso(new Date(at));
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
  cure: { de: "Kur oder Reha", en: "Cure or rehab" },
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

/** What somebody wrote, in the quote marks of the reader's language. */
/** What an ad says at a glance. */
export const adFacts = (j: { start?: string; seats?: number; place?: string; hours?: string; pay?: string }) =>
  [(j.seats ?? 1) > 1 && t(`${j.seats} Stellen`, `${j.seats} openings`), j.start && (j.start <= iso(new Date()) ? t("ab sofort", "right away") : t(`ab ${longDay(j.start)}`, `from ${longDay(j.start)}`)), j.place, j.hours, j.pay].filter(Boolean) as string[];
/** What somebody hears who is well again: their shifts, a doctor's note that runs longer, a sick note that is gone. */
export const welcome = (s: { says?: string[] }) => [t("Schön, dass du wieder da bist.", "Good to have you back."), ...(s.says ?? [])].join(" ");
export const quoted = (s: string) => t(`„${s}“`, `“${s}”`);
