<script module lang="ts">
  /** The working days of a leave that are still to come. */
  export function ahead(a: Absence, holidays: FreeDay[]): string[] {
    const today = iso(new Date()), free = new Set(holidays.filter((h) => h.share === 1).map((h) => h.day));
    return Array.from({ length: 366 }, (_, i) => add(a.first, i)).filter((d) => d <= a.last! && d >= today && weekday(d) % 6 && !free.has(d));
  }
</script>

<script lang="ts">
  // Giving a leave back, all of it or some days: every day is one to press.
  // Whoever leads somebody asks for days of theirs the same way.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Absence, type FreeDay } from "../api.ts";
  import { add, dayName, days, iso, span, weekday } from "../words.ts";
  let { a, holidays, asks = "", onclose, ondone }: { a: Absence; holidays: FreeDay[]; /** Whom one asks for the days. */ asks?: string; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const all = ahead(a, holidays);
  // svelte-ignore state_referenced_locally
  let on = $state.raw(new Set(asks && all.length > 1 ? [] : all)), why = $state("");
  // One asks for days in a row: the first and the last are pressed.
  const flip = (d: string) => {
    const [from] = on;
    if (!asks) on = new Set(on.has(d) ? [...on].filter((x) => x !== d) : [...on, d]);
    else on = new Set(on.size === 1 && from ? all.filter((x) => (x >= from && x <= d) || (x >= d && x <= from)) : [d]);
  };
  /** The picked days as stretches: what lies between two of them goes along. */
  const parts = $derived(all.reduce<[string, string][]>((l, d, i) => (on.has(d) ? (i && on.has(all[i - 1]!) ? (l.at(-1)![1] = d) : l.push([d, d]), l) : l), []));
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      if (asks) {
        const [first, last] = [[...on][0]!, [...on].at(-1)!];
        await api.askForDaysBack({ id: a.id, first, last, why });
        tell(t(`Gefragt. ${asks} antwortet dir selbst, auch ein Nein ist in Ordnung.`, `Asked. ${asks} answers you, and a no is fine too.`));
        ondone();
        return onclose();
      }
      if (on.size === all.length) await api.cancelAbsence({ id: a.id });
      // From the back, so the entry in front keeps its name.
      else for (const [first, last] of parts.toReversed()) await api.cancelAbsence({ id: a.id, first, last });
      tell(t(`Zurückgegeben: ${days(on.size)}.`, `Given back: ${days(on.size)}.`), { undo: on.size === all.length || parts.length === 1 });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={asks ? t(`${asks} um Tage bitten`, `Ask ${asks} for days`) : t("Welche Tage gibst du zurück?", "Which days do you give back?")} {onclose}>
  <div class="stack">
    <p class="says">{asks ? t(`${asks} hat ${span(a.first, a.last)} frei. Das ist zugesagt und gilt, zurückgeben kann die Tage nur ${asks}. Tipp an, welche du brauchst.`, `${asks} is off ${span(a.first, a.last)}. That is agreed and holds, only ${asks} can give the days back. Press which ones you need.`) : t(`Dein Urlaub ist ${span(a.first, a.last)}. Tipp an, was du behalten möchtest.`, `Your leave is ${span(a.first, a.last)}. Press what you would like to keep.`)}</p>
    <div class="g" role="group" aria-label={asks ? t("Diese Tage brauchst du", "The days you need") : t("Diese Tage zurückgeben", "Give these days back")}>
      {#each all as d (d)}<button type="button" style:grid-column={weekday(d)} class:on={on.has(d)} class:ask={asks} aria-pressed={on.has(d)} onclick={() => flip(d)}><small>{dayName(d, "short")}</small> <span>{+d.slice(8)}.{+d.slice(5, 7)}.</span></button>{/each}
    </div>
    {#if asks}<input class="in" bind:value={why} placeholder={t("Warum? Zum Beispiel: Zwei sind krank, der Ofen steht sonst.", "Why? For example: two are ill, the oven would stand still.")} aria-label={t("Warum du die Tage brauchst", "Why you need the days")} />{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if asks}
      <button class="b p l" disabled={!on.size || !why.trim() || doing.now} onclick={save}>{on.size ? t(`Um ${days(on.size)} bitten`, `Ask for ${days(on.size)}`) : t("Nichts ausgewählt", "Nothing picked")}</button>
      <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
    {:else}
      <button class="b p l" disabled={!on.size || doing.now} onclick={save}>{on.size === all.length ? t("Alles zurückgeben", "Give it all back") : on.size ? t(`${days(on.size)} zurückgeben`, `Give back ${days(on.size)}`) : t("Nichts ausgewählt", "Nothing picked")}</button>
      <button class="b q l" onclick={onclose}>{t("Alles behalten", "Keep it all")}</button>
    {/if}
  {/snippet}
</Sheet>

<style>
  .g {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 6px;
  }
  .g button {
    display: grid;
    justify-items: center;
    gap: 2px;
    min-height: 52px;
    padding: 7px 4px;
    border: 0;
    border-radius: 12px;
    background: var(--light);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }
  .g button.on {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--ink);
    text-decoration: line-through;
  }
  .g button.ask.on {
    text-decoration: none;
  }
  small {
    font-size: var(--t-mark);
    font-weight: 400;
  }
</style>
