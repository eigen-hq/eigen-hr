<script lang="ts">
  // When in the week somebody cannot work, said once. Nobody asks why.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, first, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type Block, type PlanPerson } from "../api.ts";
  import { cannotOn } from "../plan.ts";
  import { dayName, field, hours, iso, longDay, minutes, week } from "../words.ts";
  let { times, person, onclose, ondone }: { times: Block[]; /** Somebody else's, for who plans. */ person?: PlanPerson; onclose: () => void; ondone: () => void } = $props();
  const fixed = (b: Block) => !!person && !!b.firm;
  type Kind = "free" | "all" | "after" | "before" | "span";
  type Row = { weekday: number; kind: Kind; from: number; to: number; /** Said by the person themselves, so not for who plans to change. */ firm?: string };
  const kindOf = (b: Block): Kind => (b.from === 0 && b.to >= 1440 ? "all" : b.to >= 1440 ? "after" : b.from === 0 ? "before" : "span");
  // svelte-ignore state_referenced_locally
  const rowsOf = (l: Block[]) =>
    week.flatMap((d): Row[] => {
      const on = l.filter((b) => b.weekday === d && !b.day).map((b) => ({ weekday: d, kind: kindOf(b), from: b.from || 840, to: b.to >= 1440 ? 840 : b.to, firm: fixed(b) ? cannotOn([b], d) : undefined }));
      return on.length ? on : [{ weekday: d, kind: "free", from: 840, to: 840 }];
    });
  // svelte-ignore state_referenced_locally
  const f = $state({ times: rowsOf(times), day: "" });
  const before = JSON.stringify(f.times);
  /** What was said about a weekday takes the place of what stood there, the other days stay. */
  const said = new Said(f, reads("times"), { fresh: false, show: { times: (l: Block[]) => rowsOf([...times.filter((b) => fixed(b) || !l.some((x) => x.weekday === b.weekday)), ...l]) } });
  // svelte-ignore state_referenced_locally
  let single = $state.raw(times.filter((b) => b.day).map((b) => ({ day: b.day!, fixed: fixed(b), says: cannotOn([b], b.weekday, b.day!) })));
  const today = iso(new Date());
  const name = (d: number) => dayName(`2024-01-${String(7 + d).padStart(2, "0")}`);
  const kinds: [Kind, string][] = [["free", t("geht immer", "always works")], ["after", t("geht nicht ab", "not from")], ["before", t("geht nicht vor", "not before")], ["span", t("geht nicht von bis", "not from, to")], ["all", t("geht gar nicht", "never works")]];
  // svelte-ignore state_referenced_locally
  let paired = $state(!!person?.notAlone);
  const doing = new Doing();
  /** A single day holds at once: it is one word, not a list to fill in. */
  const one = (d: string, works: boolean) =>
    doing.do(async () => {
      const v = await api.keepTimes({ person: person?.id, day: d, works });
      single = v.cannot.filter((b) => b.day).map((b) => ({ day: b.day!, fixed: fixed(b), says: cannotOn([b], b.weekday, b.day!) }));
      f.day = "";
      says = v.says ?? "";
      ondone();
    }, true);
  let says = $state("");
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      const l = f.times.filter((r) => r.kind !== "free" && !r.firm).map((r) => ({ weekday: r.weekday, from: r.kind === "all" || r.kind === "before" ? 0 : r.from, to: r.kind === "all" || r.kind === "after" ? 1440 : r.to }));
      if (f.day) await api.keepTimes({ person: person?.id, day: f.day, works: false });
      // A sentence about one day leaves the week as it is.
      const same = JSON.stringify(f.times) === before && paired === !!person?.notAlone;
      const v = f.day && same ? { says: "" } : await api.keepTimes({ person: person?.id, times: l, notAlone: person && paired !== !!person.notAlone ? paired : undefined });
      tell(t("Gemerkt. Der nächste Plan richtet sich danach.", "Kept. The next plan goes around it."), { undo: true });
      ondone();
      if (v.says) says = v.says;
      else onclose();
    }, true);
</script>

<Sheet title={person ? person.name : t("Wann geht es bei dir nicht?", "When does it not work for you?")} {onclose}>
  <form class="stack" id="times" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
    {#if person}
      <p class="says">{t(`In dieser Woche ${hours(person.planned ?? 0)} von ${hours(person.due ?? 0)}. Wann es bei ${first(person.name)} jede Woche nicht geht:`, `${hours(person.planned ?? 0)} of ${hours(person.due ?? 0)} this week. When it does not work for ${first(person.name)}, every week:`)}</p>
    {:else}<p class="says">{t("Der Plan geht darum herum. Warum, will hier niemand wissen. Urlaub kostet das nicht, die Stunden liegen dann an anderen Tagen.", "The plan goes around it. Nobody wants to know why. It costs no leave, the hours lie on other days then.")}</p>{/if}
    <Say {said} hint={t("Freitags ab 14 Uhr nicht", "Not on Fridays from 14:00")} />
    <ul>
      {#each f.times as r, i (i)}
        <li>
          <b>{name(r.weekday)}</b>
          {#if r.firm}<span class="firm">{r.firm}</span>
          {:else}<select class="in" bind:value={r.kind} aria-label={name(r.weekday)}>{#each kinds as [k, w] (k)}<option value={k}>{w}</option>{/each}</select>
          {#if r.kind === "after" || r.kind === "span"}<input class="in" type="time" step="900" value={field(r.from)} aria-label={t(`${name(r.weekday)} ab`, `${name(r.weekday)} from`)} onchange={(e) => (r.from = minutes(e.currentTarget.value) || r.from)} />{/if}
          {#if r.kind === "before" || r.kind === "span"}<input class="in" type="time" step="900" value={field(r.to)} aria-label={t(`${name(r.weekday)} bis`, `${name(r.weekday)} to`)} onchange={(e) => (r.to = minutes(e.currentTarget.value) || r.to)} />{/if}{/if}
        </li>
      {/each}
    </ul>
    {#if f.times.some((r) => r.firm)}<p class="says small">{t(`Was ohne Auswahl dasteht, ist fest. Ändert sich daran etwas, sagt ${first(person!.name)} es selbst.`, `What stands there without a choice is settled. If it changes, ${first(person!.name)} says so.`)}</p>{/if}
    <section>
      <h3>{t("Nur an einem Tag", "Only on one day")}</h3>
      {#if single.length}
        <ul class="days">
          {#each single as s (s.day)}<li><span><b>{dayName(s.day)}, {longDay(s.day)}</b> {s.says}</span>{#if !s.fixed}<button type="button" class="b" disabled={doing.now} aria-label={t(`${dayName(s.day)}, ${longDay(s.day)} geht doch`, `${dayName(s.day)}, ${longDay(s.day)} works after all`)} onclick={() => one(s.day, true)}>{t("Geht doch", "Works after all")}</button>{/if}</li>{/each}
        </ul>
      {/if}
      <div class="add"><input class="in" type="date" min={today} bind:value={f.day} aria-label={t("Tag, an dem es nicht geht", "Day that does not work")} /><button type="button" class="b" disabled={!f.day || doing.now} onclick={() => one(f.day, false)}><Icon name="plus" size={13} />{t("Geht nicht", "Does not work")}</button></div>
    </section>
    {#if person}
      <section>
        <label class="check"><input type="checkbox" bind:checked={paired} /><span>{t("Nie allein in einer Schicht", "Never alone in a shift")}<small>{t("Gut für neue Leute, Azubis und alle unter 18: Es ist immer jemand dabei, der allein arbeiten darf.", "Good for new people, apprentices and everyone under 18: somebody who may work alone is always there too.")}</small></span></label>
      </section>
    {/if}
    {#if says}<p class="says note" role="status">{says}</p>{/if}
    {#if person}<div class="acts"><a class="b q" href="/time?person={person.id}">{t("Arbeitszeit", "Working time")}</a><a class="b q" href="/people/{person.id}">{t("Akte", "File")}</a></div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="times" disabled={doing.now}>{t("Für die Pläne merken", "Keep it for the plans")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  ul {
    display: grid;
    gap: 4px;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    min-height: 2.75rem;
  }
  li b {
    width: 5.75rem;
    font-weight: 500;
  }
  li select {
    flex: 1 1 6.5rem;
    width: auto;
    min-width: 0;
  }
  /* The time has its place beside the choice, so no day below moves. */
  li input.in {
    flex: 0 0 7.25rem;
    width: auto;
    min-width: 0;
  }
  h3 {
    margin-bottom: 8px;
  }
  .check small {
    display: block;
    color: var(--t2);
  }
  .firm {
    display: grid;
    align-items: center;
    min-height: 40px;
    color: var(--t2);
  }
  .days li {
    justify-content: space-between;
    color: var(--t2);
  }
  .days b {
    width: auto;
    color: var(--ink);
  }
  .add {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .days + .add {
    margin-top: 12px;
  }
  .add input {
    flex: 1 1 9.375rem;
    width: auto;
  }
  .note {
    color: var(--ink);
  }
</style>
