import { lang, t } from "@cell/app";

/** Money as someone types it (3.000, 3000,50, 14.60) in cents; nothing typed is undefined. */
export function cents(v: string): number | undefined {
  const s = v.replace(/[^\d.,]/g, "");
  if (!s) return undefined;
  const cut = Math.max(s.lastIndexOf(","), s.lastIndexOf("."));
  // The last mark is the decimal one when one or two digits follow it.
  const dec = cut >= 0 && s.length - cut - 1 <= 2;
  const whole = (dec ? s.slice(0, cut) : s).replace(/[.,]/g, ""), part = dec ? s.slice(cut + 1).padEnd(2, "0") : "00";
  return Number(whole || 0) * 100 + Number(part);
}
/** A number as someone types it, with a comma or a point; nothing or no number is undefined. */
export function decimal(v = ""): number | undefined {
  const s = v.trim().replace(",", ".").replace("\u2212", "-");
  return s && Number.isFinite(Number(s)) ? Number(s) : undefined;
}
/** And back into a field. */
export const typed = (c?: number) => (c ? (c / 100).toLocaleString(lang === "de" ? "de-DE" : "en-GB", { minimumFractionDigits: c % 100 ? 2 : 0 }) : "");
/** Minutes as hours in a field: 37,5. */
export const inHours = (m: number) => (m ? String(Math.round((m / 60) * 100) / 100).replace(".", t(",", ".")) : "");
/** And as somebody types them: 3,5 or 3:30. */
export function minutesOf(v: string): number {
  const clock = v.trim().match(/^(\d+):(\d\d)$/);
  return clock ? +clock[1]! * 60 + +clock[2]! : Math.round((decimal(v) ?? 0) * 60);
}
