<script lang="ts">
  // When in the week somebody cannot work, said once. Nobody asks why.
  import { Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Block, type PlanPerson } from "../api.ts";
  import { dayName, field, hours, minutes, week } from "../words.ts";
  let { times, person, onclose, ondone }: { times: Block[]; /** Somebody else's, for who plans. */ person?: PlanPerson; onclose: () => void; ondone: () => void } = $props();
  type Kind = "free" | "all" | "after" | "before" | "span";
  type Row = { weekday: number; kind: Kind; from: number; to: number };
  const kindOf = (b: Block): Kind => (b.from === 0 && b.to >= 1440 ? "all" : b.to >= 1440 ? "after" : b.from === 0 ? "before" : "span");
  // svelte-ignore state_referenced_locally
  let rows = $state<Row[]>(
    week.flatMap((d) => {
      const l = times.filter((b) => b.weekday === d).map((b) => ({ weekday: d, kind: kindOf(b), from: b.from || 840, to: b.to >= 1440 ? 840 : b.to }));
      return l.length ? l : [{ weekday: d, kind: "free" as Kind, from: 840, to: 840 }];
    }),
  );
  const name = (d: number) => dayName(`2024-01-${String(7 + d).padStart(2, "0")}`);
  const kinds: [Kind, string][] = [["free", t("geht immer", "always works")], ["after", t("geht nicht ab", "not from")], ["before", t("geht nicht vor", "not before")], ["span", t("geht nicht von bis", "not from, to")], ["all", t("geht gar nicht", "never works")]];
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const l = rows.filter((r) => r.kind !== "free").map((r) => ({ weekday: r.weekday, from: r.kind === "all" || r.kind === "before" ? 0 : r.from, to: r.kind === "all" || r.kind === "after" ? 1440 : r.to }));
      await api.keepTimes({ person: person?.id, times: l });
      tell(t("Gemerkt. Der nächste Plan richtet sich danach.", "Kept. The next plan goes around it."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={person ? person.name : t("Wann geht es bei dir nicht?", "When does it not work for you?")} {onclose}>
  <div class="stack">
    {#if person}
      <p class="says">{t(`In dieser Woche ${hours(person.planned)} von ${hours(person.due ?? 0)}. Wann es bei ${first(person.name)} jede Woche nicht geht:`, `${hours(person.planned)} of ${hours(person.due ?? 0)} this week. When it does not work for ${first(person.name)}, every week:`)}</p>
    {:else}<p class="says">{t("Das gilt jede Woche, der Plan geht darum herum. Warum, will hier niemand wissen. Für einzelne Tage nimm Urlaub.", "This holds every week, the plan goes around it. Nobody wants to know why. For single days take time off.")}</p>{/if}
    <ul>
      {#each rows as r, i (i)}
        <li>
          <b>{name(r.weekday)}</b>
          <select class="in" bind:value={r.kind} aria-label={name(r.weekday)}>{#each kinds as [k, w] (k)}<option value={k}>{w}</option>{/each}</select>
          {#if r.kind === "after" || r.kind === "span"}<input class="in" type="time" step="900" value={field(r.from)} aria-label={t(`${name(r.weekday)} ab`, `${name(r.weekday)} from`)} onchange={(e) => (r.from = minutes(e.currentTarget.value) || r.from)} />{/if}
          {#if r.kind === "before" || r.kind === "span"}<input class="in" type="time" step="900" value={field(r.to)} aria-label={t(`${name(r.weekday)} bis`, `${name(r.weekday)} to`)} onchange={(e) => (r.to = minutes(e.currentTarget.value) || r.to)} />{/if}
        </li>
      {/each}
    </ul>
    {#if person}<div class="acts"><a class="b q" href="/time?person={person.id}">{t("Arbeitszeit", "Working time")}</a><a class="b q" href="/people/{person.id}">{t("Akte", "File")}</a></div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now} onclick={save}>{t("Merken", "Keep it")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  ul {
    display: grid;
    gap: 8px;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  li b {
    width: 6.5rem;
    font-weight: 500;
  }
  li select {
    flex: 1 1 9.375rem;
    width: auto;
  }
  li input {
    width: 8.25rem;
  }
</style>
