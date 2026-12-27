// What the tablet knows and sends. It knows first names and nothing more.
// Each press is sealed for the server the moment it is made, so what waits
// here for the network is of no use to who takes the tablet.
import { Fault } from "@cell/app/api";
import { lang, t } from "@cell/app/words";

export type Face = { id: string; name: string; short: string; how: "pin" | "birthday" | "code" };
export type Stretch = { from: number; to: number };
export type Day = { name: string; state: "out" | "in" | "break" | "done"; work: Stretch[]; break: number; due: number; rest?: number; before?: { day: string; work: Stretch[]; break: number; forgot: boolean }; hours?: number };
export type Press = "look" | "pick" | "start" | "break" | "stop" | "rest" | "end" | "hours";
type Page = { name: string; company: string; now: string; zone: string; key: string; people: Face[] };
type Kept = { id: string; person: string; at: number; sealed: string };
type Misfit = { person: string; at: number; why: string };

const token = location.pathname.split("/")[2] ?? "";
// One tablet may have had another link before: what it kept for that one stays apart.
const slot = (name: string) => `clock.${token.slice(-6)}.${name}`;
function read<T>(name: string, none: T): T {
  try {
    return (JSON.parse(localStorage.getItem(slot(name)) ?? "null") as T) ?? none;
  } catch {
    return none;
  }
}
function keep(name: string, v: unknown) {
  try {
    localStorage.setItem(slot(name), JSON.stringify(v));
  } catch {
    // A full or closed store: then it only works with a network.
  }
}

class Clock {
  page = $state.raw<Page | undefined>(read<Page | undefined>("page", undefined));
  /** The server answers. */
  online = $state(true);
  closed = $state.raw<Fault>();
  kept = $state.raw<Kept[]>(read<Kept[]>("kept", []));
  misfits = $state.raw<Misfit[]>(read<Misfit[]>("misfits", []));
  /** How far this device's clock is off, in milliseconds. */
  #off = read("off", 0);
  now = $state(new Date(Date.now() + this.#off));
  /** Who was here at last, in memory only, to recommend the right button without a network. */
  #last = new Map<string, Day["state"]>();

  tick = () => (this.now = new Date(Date.now() + this.#off));

  async #call<T>(path: string, body: object = {}): Promise<T> {
    let res: Response;
    try {
      res = await fetch("/clock/" + path, { method: "POST", headers: { "Content-Type": "application/json", "X-Clock": token, "X-Lang": lang }, body: JSON.stringify(body), signal: AbortSignal.timeout(8000) });
    } catch {
      this.online = false;
      throw new Fault({ error: t("Gerade ist kein Netz da.", "There is no network right now."), code: "away" });
    }
    const json = await res.json().catch(() => undefined);
    // Something between here and the server answered in its place.
    if (!json || res.status >= 500) {
      this.online = false;
      throw new Fault({ error: t("Der Server antwortet gerade nicht.", "The server does not answer right now."), code: "away" });
    }
    this.online = true;
    if (!res.ok) throw new Fault(json, res.status);
    return json as T;
  }

  /** Reads who uses the clock and sends what is left over. */
  refresh = async () => {
    try {
      const p = await this.#call<Page>("now");
      this.#off = Date.parse(p.now) - Date.now();
      this.page = p;
      keep("page", p);
      keep("off", this.#off);
      await this.send();
    } catch (e) {
      if (e instanceof Fault && e.status === 404) this.#shut(e);
    }
  };

  /** The clock was closed: nothing of it stays on the tablet. */
  #shut(e: Fault) {
    this.closed = e;
    this.page = undefined;
    for (const n of ["page", "off", "kept", "misfits"]) localStorage.removeItem(slot(n));
    if ("caches" in window) void caches.keys().then((l) => l.forEach((k) => k.startsWith("clock") && caches.delete(k)));
  }

  async #seal(person: string, pin: string, press: Press, more: { proof?: string; day?: string; to?: number }) {
    const raw = Uint8Array.from(atob(this.page!.key), (c) => c.charCodeAt(0));
    const key = await crypto.subtle.importKey("spki", raw, { name: "RSA-OAEP", hash: "SHA-256" }, false, ["encrypt"]);
    const id = [...crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, "0")).join("");
    const at = Date.now() + this.#off;
    const plain = JSON.stringify({ i: id, p: person, n: pin, d: press, t: Math.floor(at / 1000), c: more.proof, y: more.day, e: more.to });
    const sealed = await crypto.subtle.encrypt({ name: "RSA-OAEP" }, key, new TextEncoder().encode(plain));
    return { id, person, at, sealed: btoa(String.fromCharCode(...new Uint8Array(sealed))) };
  }

  /**
   * Presses something for a person. What changes their day is kept first and
   * then sent, so it is never lost; without a network it stays here, and the
   * answer is undefined.
   */
  press = async (person: string, pin: string, press: Press, more: { proof?: string; day?: string; to?: number } = {}): Promise<Day | undefined> => {
    const k = await this.#seal(person, pin, press, more);
    if (press === "look" || press === "pick" || press === "hours") {
      await this.send(); // what waits happened before
      const day = this.#know(person, await this.#call<Day>("press", { sealed: k.sealed }));
      if (press === "pick") await this.refresh(); // from now on their face asks for the PIN, also without a network
      return day;
    }
    this.#keep([...this.kept, k]);
    const day = await this.send(k.id);
    if (!day) this.#last.set(person, press === "start" ? "in" : press === "break" ? "break" : "done");
    return day;
  };
  #know(person: string, d: Day) {
    this.#last.set(person, d.state);
    return d;
  }
  /** How someone most likely is, when nobody can be asked. */
  guess = (person: string): Day["state"] => this.#last.get(person) ?? "out";

  #keep(l: Kept[]) {
    this.kept = l;
    keep("kept", l);
  }
  #sending: Promise<Day | undefined> | undefined;
  /** Sends what waits, in its order. Answers with the day of the press asked for, and throws what the server said to it. */
  send = (want?: string): Promise<Day | undefined> => {
    const mine = (this.#sending ?? Promise.resolve(undefined)).catch(() => undefined).then(() => this.#sendAll(want));
    this.#sending = mine;
    return mine;
  };
  async #sendAll(want?: string): Promise<Day | undefined> {
    let day: Day | undefined;
    const waits = new Set<string>(); // who has to wait after wrong PINs holds nobody else up
    for (let k; (k = this.kept.find((k) => !waits.has(k.person))); ) {
      const { id, person, at } = k, done = () => this.#keep(this.kept.filter((k) => k.id !== id));
      try {
        const d = this.#know(person, await this.#call<Day>("press", { sealed: k.sealed }));
        if (id === want) day = d;
        done();
      } catch (e) {
        const f = e as Fault;
        if (f.code === "away") return day; // it stays for later
        if (f.status === 429 && id !== want) {
          if (f.code !== "wait") return day;
          waits.add(person);
          continue;
        }
        done();
        if (id === want) throw f;
        const why = f.code === "wrong" ? t("Die PIN war falsch. Sag deiner Leitung, wie der Tag war. Sie trägt ihn ein.", "The PIN was wrong. Tell your lead how the day was. They enter it.") : f.detail + " " + f.next;
        this.misfits = [...this.misfits.filter((m) => m.at > Date.now() - 3 * 864e5), { person, at, why }];
        keep("misfits", this.misfits);
      }
    }
    return day;
  }
  /** What did not fit is told to the person once, after their PIN. */
  seen = (person: string) => {
    this.misfits = this.misfits.filter((m) => m.person !== person);
    keep("misfits", this.misfits);
  };

  time = (at: Date | number = this.now) => new Intl.DateTimeFormat(lang === "de" ? "de-DE" : "en-GB", { hour: "2-digit", minute: "2-digit", timeZone: this.page?.zone }).format(at);
  date = (at: Date | number = this.now) => new Intl.DateTimeFormat(lang === "de" ? "de-DE" : "en-GB", { weekday: "long", day: "numeric", month: "long", timeZone: this.page?.zone }).format(at);
  /** Minutes since midnight where the company is. */
  minute = () => {
    const [h, m] = this.time().split(":").map(Number);
    return h! * 60 + m!;
  };
}
export const clock = new Clock();

/** Opens without a network from then on, stays on, and can be put on the home screen. */
export function settle() {
  const link = document.createElement("link");
  link.rel = "manifest";
  link.href = location.pathname + "/app.webmanifest";
  document.head.append(link);
  void navigator.serviceWorker?.register("/clock/worker.js", { scope: "/clock/" }).then(async () => {
    // The first time nobody was there yet to keep the page and its files.
    const page = await fetch(location.pathname);
    if (!page.ok) return; // closed: nothing of it stays
    const files = performance.getEntriesByType("resource").map((r) => new URL(r.name)).filter((u) => u.origin === location.origin && u.pathname.startsWith("/assets/")).map((u) => u.pathname);
    const box = await caches.open("clock-1");
    await Promise.all([box.addAll([...new Set(files)]), box.put(location.pathname, page)]);
  }).catch(() => undefined); // without it the clock works as long as there is a network
  const awake = () => document.visibilityState === "visible" && void navigator.wakeLock?.request("screen").catch(() => undefined);
  awake();
  document.addEventListener("visibilitychange", awake);
  const every = setInterval(clock.tick, 1000), look = setInterval(clock.refresh, 5 * 60e3), rest = setInterval(() => (clock.kept.length || !clock.online) && void clock.refresh(), 20e3);
  addEventListener("online", clock.refresh);
  void clock.refresh();
  return () => {
    [every, look, rest].forEach(clearInterval);
    document.removeEventListener("visibilitychange", awake);
    removeEventListener("online", clock.refresh);
  };
}
