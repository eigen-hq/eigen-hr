// Times for an interview as people read them, in the zone the company works
// in: the applicant sees the same clock.
import { t } from "@cell/app";
import type { Applicant } from "../api.ts";

export type Meet = NonNullable<Applicant["meet"]>;
const loc = t("de-DE", "en-GB");
const show = (at: string, timeZone: string, o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(loc, { timeZone, ...o }).format(new Date(at));
export const clock = (at: string, zone: string) => show(at, zone, { hour: "numeric", minute: "2-digit" });
export const dateOf = (at: string, zone: string) => show(at, zone, { weekday: "long", day: "numeric", month: "long" });
export const moment = (at: string, zone: string) => `${dateOf(at, zone)}, ${clock(at, zone)}${t(" Uhr", "")}`;
export const leafOf = (at: string, zone: string) => ({ wd: show(at, zone, { weekday: "short" }).replace(".", ""), day: show(at, zone, { day: "numeric" }).replace(".", ""), month: show(at, zone, { month: "short" }).replace(".", "") });
/** What a clock on the company's wall shows, as UTC. */
export function utc(local: string, zone: string): string {
  const wall = new Date(`${local}:00Z`).getTime();
  const seen = (ms: number) => new Date(new Intl.DateTimeFormat("sv-SE", { timeZone: zone, dateStyle: "short", timeStyle: "medium" }).format(new Date(ms)).replace(" ", "T") + "Z").getTime();
  let ms = wall;
  for (let i = 0; i < 2; i++) ms += wall - seen(ms);
  return new Date(ms).toISOString().replace(/\.\d+Z/, "Z");
}
export const plus = (at: string, minutes: number) => new Date(new Date(at).getTime() + minutes * 60000).toISOString();
export const lasts = (m: number) => (m === 60 ? t("eine Stunde", "an hour") : m % 60 ? (m > 60 ? t(`${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")} Stunden`, `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")} hours`) : t(`${m} Minuten`, `${m} minutes`)) : t(`${m / 60} Stunden`, `${m / 60} hours`));
export const kinds = (): [string, string][] => [["here", t("Bei euch", "At your place")], ["phone", t("Telefon", "Phone")], ["video", t("Video", "Video")], ["trial", t("Probearbeiten", "Trial day")]];
export const parts = (p?: string) => (p === "morning" ? t("vormittags", "in the morning") : p === "afternoon" ? t("nachmittags", "in the afternoon") : p === "evening" ? t("nach 17 Uhr", "after 5 pm") : "");
export const placed = (m: Pick<Meet, "kind" | "place">, phone?: string) => (m.kind === "phone" ? phone || t("Telefon", "Phone") : m.kind === "video" ? t("Video", "Video") : (m.place ?? ""));
