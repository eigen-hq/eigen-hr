// What proofs, texts and briefings are called and how they stand, each in
// words once.
import { first, list, t } from "@cell/app";
import type { Shows, Topic } from "../api.ts";
import { longDay } from "../words.ts";

/** What changes when somebody shows, reads or gets something. */
export const tables = ["proofs", "briefings", "briefing_texts", "confirms", "things", "people", "settings"];

export const done = (n: Shows) => n.state === "ok";

/** How it stands for one person, in a few words. */
export function stand(n: Shows): string {
  const proof = n.sort === "proof";
  if (n.asks) return t("hat eine Frage dazu", "has a question about it");
  if (n.seen && n.state !== "ok" && !n.until) return t("bitte einmal anschauen", "please have a look"); // a lead is told no days
  switch (n.state) {
    case "ok":
      if (n.seen) return n.on ? t(`gesehen am ${longDay(n.on)}`, `seen on ${longDay(n.on)}`) : t("gesehen", "seen");
      if (proof) return n.until ? t(`gilt bis ${longDay(n.until)}`, `holds until ${longDay(n.until)}`) : n.on ? t(`vom ${longDay(n.on)}, gilt weiter`, `from ${longDay(n.on)}, goes on holding`) : t("ist da", "is there");
      return t(`bestätigt am ${longDay(n.on ?? "")}`, `confirmed on ${longDay(n.on ?? "")}`) + (n.paper ? t(", auf Papier", ", on paper") : "");
    case "said":
      return t(`war am ${longDay(n.on ?? "")}, die Bestätigung fehlt noch`, `was on ${longDay(n.on ?? "")}, the yes is still missing`);
    case "soon":
      return proof && !n.seen ? t(`läuft am ${longDay(n.until ?? "")} ab`, `runs out on ${longDay(n.until ?? "")}`) : t(`wieder dran bis ${longDay(n.until ?? "")}`, `due again by ${longDay(n.until ?? "")}`);
    case "late":
      if (n.lost) return t("hat keinen Nachweis", "has no proof");
      return n.until ? (proof && !n.seen ? t(`seit ${longDay(n.until)} abgelaufen`, `ran out on ${longDay(n.until)}`) : t(`war bis ${longDay(n.until)} dran`, `was due by ${longDay(n.until)}`)) : t("fehlt noch", "still missing");
    default:
      return n.due ? t(`hat noch Zeit bis ${longDay(n.due)}`, `has time until ${longDay(n.due)}`) : t("fehlt noch", "still missing");
  }
}

/** Who a topic still waits for, as one sentence. */
export function waiting(x: Topic): string {
  const l = x.people.filter((m) => !done(m));
  if (!l.length) return x.people.length < 5 ? list(x.people.map((m) => first(m.name))) : t(`Von allen ${x.people.length} da`, `There from all ${x.people.length}`);
  const asks = l.filter((m) => m.asks);
  if (asks.length === 1) return t(`${first(asks[0]!.name)} hat eine Frage dazu`, `${first(asks[0]!.name)} has a question about it`);
  if (asks.length) return t(`${list(asks.map((m) => first(m.name)))} haben Fragen dazu`, `${list(asks.map((m) => first(m.name)))} have questions about it`);
  if (l.length === 1) return `${first(l[0]!.name)}: ${stand(l[0]!)}`;
  const n = l.map((m) => first(m.name));
  const who = n.length > 4 ? t(`${n.slice(0, 3).join(", ")} und ${n.length - 3} weitere`, `${n.slice(0, 3).join(", ")} and ${n.length - 3} more`) : list(n);
  return l.every((m) => m.state === "open") ? t(`Noch Zeit haben ${who}`, `${who} still have time`) : t(`Noch offen bei ${who}`, `Still open for ${who}`);
}
