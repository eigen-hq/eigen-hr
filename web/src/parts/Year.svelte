<script lang="ts">
  // A year as its days: a line per month, a dot per day, time off as light.
  import { t } from "@cell/app";
  import type { Absence, FreeDay } from "../api.ts";
  import { add, holiday, iso, kind, longDay, monthName, weekday } from "../words.ts";
  let { year, absences, holidays, onpick }: { year: number; absences: Absence[]; holidays: FreeDay[]; onpick?: (d: string) => void } = $props();
  /** On a phone a day is too small for a finger: there one picks in the sheet. */
  let wide = $state(0);
  const today = iso(new Date());
  const free = $derived(new Map(holidays.map((h) => [h.day, holiday(h.name)])));
  const off = $derived.by(() => {
    const m = new Map<string, Absence>();
    for (const a of absences) if (a.state === "yes" || a.state === "asked") for (let d = a.first < `${year}-01-01` ? `${year}-01-01` : a.first, n = 0; d <= (a.last || (today > a.first ? today : a.first)) && d <= `${year}-12-31` && n < 366; d = add(d, 1), n++) m.set(d, a);
    return m;
  });
  const months = $derived(Array.from({ length: 12 }, (_, i) => {
    const m = `${year}-${String(i + 1).padStart(2, "0")}`;
    return { m, days: Array.from({ length: new Date(year, i + 1, 0).getDate() }, (_, d) => `${m}-${String(d + 1).padStart(2, "0")}`) };
  }));
  const says = (d: string) => [longDay(d), free.get(d), off.has(d) ? kind(off.get(d)!.kind) : ""].filter(Boolean).join(", ");
</script>

<div class="y" bind:clientWidth={wide}>
  {#each months as { m, days } (m)}
    <span class="m">{monthName(m + "-01", "short")}</span>
    <div class="l">
      {#each days as d (d)}
        {@const a = off.get(d)}
        {@const rest = weekday(d) === 0 || weekday(d) === 6 || free.has(d)}
        {#if d >= today && !rest && !a && onpick && wide > 760}<button class="d" class:now={d === today} aria-label={t(`${longDay(d)}: frei nehmen`, `${longDay(d)}: take it off`)} title={says(d)} onclick={() => onpick(d)}></button>
        {:else}<i class="d {a && !rest ? (a.state === 'asked' ? 'asked' : a.kind === 'rest' ? 'care' : a.kind) : ''}" class:off={a && !rest} class:rest class:free={free.has(d)} class:gone={d < today && !a} class:now={d === today} title={says(d)}></i>{/if}
      {/each}
    </div>
  {/each}
</div>

<style>
  .y {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    gap: 8px 10px;
    align-items: center;
  }
  .m {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .l {
    display: grid;
    grid-template-columns: repeat(31, minmax(0, 1fr));
    gap: 3px;
  }
  .d {
    display: block;
    height: 16px;
    padding: 0;
    border: 0;
    border-radius: 5px;
    background: color-mix(in oklch, var(--ink) 11%, transparent);
  }
  button.d:hover {
    background: color-mix(in oklch, var(--ink) 34%, transparent);
  }
  .gone {
    opacity: 0.55;
  }
  .rest {
    background: color-mix(in oklch, var(--ink) 4%, transparent);
    opacity: 1;
  }
  .free {
    background: none;
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--ink) 26%, transparent);
  }
  .off {
    background: var(--light);
    box-shadow: 0 0 12px -3px color-mix(in oklch, var(--g1) 60%, transparent);
  }
  :is(.sick, .child, .care, .cure) {
    background: color-mix(in oklch, var(--ink) 44%, transparent);
    box-shadow: none;
  }
  .asked {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .now:not(:focus-visible) {
    outline: 2px solid var(--ink);
    outline-offset: 1px;
  }
  @media (max-width: 45em) {
    .y {
      grid-template-columns: 30px minmax(0, 1fr);
      gap: 4px 6px;
    }
    .l {
      gap: 2px;
    }
    .d {
      height: 14px;
      border-radius: 3px;
    }
  }
</style>
