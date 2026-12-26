// Next week at a glance: how many are there on each day, who is not, and the
// one sentence that says it. The page's headline and the card both read it.
import { data, first, list, t } from "@cell/app";
import { api } from "./api.ts";
import { add, dayName, iso, monday } from "./words.ts";

export class NextWeek {
  #from = add(monday(iso(new Date())), 7);
  #off = data(() => api.listAway({ from: this.#from, to: add(this.#from, 6) }), ["absences", "freedays", "people", "terms", "shifts", "plans"]);
  /** Monday to Friday, and a weekend day only where somebody works it. */
  days = $derived((this.#off.value?.there ?? []).map((d) => ({ ...d, feast: this.#off.value!.holidays.find((h) => h.day === d.day)?.name })).filter((d, i) => i < 5 || d.of));
  #work = $derived(this.days.filter((d) => d.of));
  /** Known, and more than one works here. */
  on = $derived(this.#work.some((d) => d.of > 1));
  /** The names, as long as one can read them at a glance; else the day most are missing on. */
  says = $derived.by(() => {
    if (!this.on) return "";
    const gone = [...Map.groupBy(this.#work.flatMap((d) => d.away), (x) => x.person).values()].map((l) => ({ name: first(l[0]!.name), sure: l.some((x) => !x.asked && !x.open) })).sort((a, b) => +b.sure - +a.sure);
    if (!gone.length) return t("Nächste Woche sind alle da.", "Everyone is here next week.");
    if (gone.length > 3) {
      const most = this.#work.reduce((a, d) => (d.of - d.least > a.of - a.least ? d : a));
      return t(`Nächste Woche fehlen am ${dayName(most.day)} die meisten: ${most.of - most.least} von ${most.of}.`, `Next week most are away on ${dayName(most.day)}: ${most.of - most.least} of ${most.of}.`);
    }
    const i = gone.findIndex((x) => !x.sure);
    const names = gone.map((x, n) => (n === i ? t(`vielleicht ${x.name}`, `maybe ${x.name}`) : x.name));
    return t(`Nächste Woche ${gone.length > 1 ? "fehlen" : "fehlt"} ${list(names)}.`, `Away next week: ${list(names)}.`);
  });
}
