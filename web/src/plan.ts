// What the pages of the shift plan share: how a shift is said, and the
// change that asks once when something speaks against it.
import { asFault, first, t, type Fault } from "@cell/app";
import type { Block, Plan } from "./api.ts";
import { add, between, clock, dayName, hours, iso, longDay, span } from "./words.ts";

/** 6:30–15:00 */
export const times = (s: { from: number; to: number }) => `${clock(s.from)}–${clock(s.to)}`;
/** heute, morgen, am Montag; further off with the date, unless the week is clear anyway. */
export function soon(day: string, date = true): string {
  const n = between(iso(new Date()), day);
  if (n === 0) return t("heute", "today");
  if (n === 1) return t("morgen", "tomorrow");
  return !date || (n > 0 && n < 7) ? t(`am ${dayName(day)}`, `on ${dayName(day)}`) : t(`am ${dayName(day)}, ${longDay(day)}`, `on ${dayName(day)}, ${longDay(day)}`);
}
/** 4. bis 10. Januar */
export const weekOf = (monday: string) => span(monday, add(monday, 6));
/** Hours in a tight place: 32, or 28:30. */
export const short = (min: number) => (min % 60 ? hours(min).replace(" h", "") : String(min / 60));
export const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
export const list = (l: string[]) => new Intl.ListFormat(t("de-DE", "en-GB")).format(l.map(first));

/** Why somebody's row says something on a day without a shift. A single day counts before what holds every week. */
export function cannotOn(blocks: Block[] | undefined, weekday: number, day = ""): string {
  const b = (day && blocks?.find((x) => x.day === day)) || blocks?.find((x) => !x.day && x.weekday === weekday);
  if (!b) return "";
  if (b.from === 0 && b.to >= 1440) return b.day ? t("frei", "off") : t("geht nicht", "cannot");
  if (b.to >= 1440) return t(`nicht ab ${clock(b.from)}`, `not from ${clock(b.from)}`);
  if (b.from === 0) return t(`nicht vor ${clock(b.to)}`, `not before ${clock(b.to)}`);
  return t(`nicht ${times(b)}`, `not ${times(b)}`);
}

/** A change to the plan. What is merely not good is refused once: `ask` then holds the reason and the way to do it all the same. */
export type Ask = { fault: Fault; anyway?: () => Promise<void> };
export async function change(f: (anyway?: boolean) => Promise<Plan>, set: (p: Plan) => void): Promise<Ask | undefined> {
  try {
    set(await f());
  } catch (e) {
    const fault = asFault(e);
    return { fault, anyway: fault.code === "better-not" ? async () => set(await f(true)) : undefined };
  }
}
