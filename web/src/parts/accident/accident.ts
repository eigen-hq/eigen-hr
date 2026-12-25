// What an accident at work is called and when it was, in words once.
import { t } from "@cell/app";
import type { Accident } from "../../api.ts";
import { add, clock, dayName, iso, longDay } from "../../words.ts";

/** What changes when somebody writes something about an accident. */
export const tables = ["accidents", "accident_away", "absences", "settings", "people", "payfacts"];

/** The insurer's page where the report is entered. */
export const portal = "https://serviceportal-uv.dguv.de/";

/** Yesterday, on Tuesday, on 3 March. */
export function on(d: string): string {
  const today = iso(new Date());
  if (d === today) return t("heute", "today");
  if (d === add(today, -1)) return t("gestern", "yesterday");
  return d > add(today, -7) ? t(`am ${dayName(d)}`, `on ${dayName(d)}`) : t(`am ${longDay(d)}`, `on ${longDay(d)}`);
}
/** Tuesday, 3 March, 7:35. */
export const when = (a: Pick<Accident, "day" | "minute">) => `${dayName(a.day)}, ${longDay(a.day)}${a.minute == null ? "" : t(`, ${clock(a.minute)} Uhr`, `, ${clock(a.minute)}`)}`;

/** The accident insurers by trade, the way people find theirs. */
export const insurers = [
  { key: "BGN", label: t("BGN, Lebensmittel und Gastgewerbe", "BGN, food and hospitality") },
  { key: "BGHW", label: t("BGHW, Handel und Lager", "BGHW, shops and warehouses") },
  { key: "BGW", label: t("BGW, Gesundheit, Pflege, Friseure", "BGW, health, care, hairdressers") },
  { key: "BG BAU", label: t("BG BAU, Bau und Reinigung", "BG BAU, building and cleaning") },
  { key: "BGHM", label: t("BGHM, Holz und Metall", "BGHM, wood and metal") },
  { key: "BG Verkehr", label: t("BG Verkehr, Transport und Fahrdienste", "BG Verkehr, transport") },
  { key: "VBG", label: t("VBG, Büro, Beratung, Sicherheit und vieles mehr", "VBG, offices, consulting, security and many more") },
  { key: "BG ETEM", label: t("BG ETEM, Energie, Elektro, Druck, Textil", "BG ETEM, energy, electrical, print, textile") },
  { key: "BG RCI", label: t("BG RCI, Chemie und Rohstoffe", "BG RCI, chemicals and raw materials") },
];
