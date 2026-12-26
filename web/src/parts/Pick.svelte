<script lang="ts">
  // Days to pick from, first and last, with what matters beside them: public
  // holidays, one's own time off, and who of the team is away.
  import { list, t } from "@cell/app";
  import { add, dayName, iso, longDay, monday, monthName, span, week, weekday, weekLetters } from "../words.ts";
  type Mark = { free?: string; own?: boolean; who?: string[] };
  let { first = $bindable(""), last = $bindable(""), min = "", marks = {}, whole = true, onmonth }: { first?: string; last?: string; min?: string; marks?: Record<string, Mark>; /** Offers whole weeks to press. */ whole?: boolean; onmonth?: (from: string, to: string) => void } = $props();
  // svelte-ignore state_referenced_locally
  let month = $state((first || iso(new Date())).slice(0, 7) + "-01"), over = $state("");
  // Always six weeks: what lies below stays where it is from month to month.
  const grid = $derived(Array.from({ length: 42 }, (_, i) => add(monday(month), i)));
  $effect(() => onmonth?.(grid[0]!, grid.at(-1)!));
  // Every month one press away: a wish is mostly some months ahead.
  const next = (m: string, n: number) => {
    const d = new Date(m + "T12:00:00Z");
    d.setUTCMonth(d.getUTCMonth() + n);
    return d.toISOString().slice(0, 7) + "-01";
  };
  // svelte-ignore state_referenced_locally
  const start = min ? min.slice(0, 7) + "-01" : next(month < iso(new Date()) ? month : iso(new Date()).slice(0, 7) + "-01", -3);
  const months = Array.from({ length: 20 }, (_, i) => next(start, i));
  let strip = $state<HTMLElement>();
  $effect(() => {
    const on = strip?.querySelector<HTMLElement>(`[data-m="${month}"]`);
    if (on) strip!.scrollLeft = on.offsetLeft - strip!.offsetLeft - (on.dataset.m === months[0] ? 0 : 44);
  });
  /** Monday to Friday, the weeks that begin in this month. */
  const weeks = $derived(grid.filter((d, i) => i % 7 === 0 && d.slice(0, 7) === month.slice(0, 7) && !(min && d < min)).map((d) => [d, add(d, 4)] as const));
  const end = $derived(last || over || first);
  function press(d: string) {
    if (!first || last || d < first) (first = d), (last = "");
    else last = d;
    over = "";
  }
  let box = $state<HTMLElement>();
  // Days that came from elsewhere, said in a sentence or suggested, are to be seen.
  $effect(() => {
    if (first && !box?.contains(document.activeElement)) month = first.slice(0, 7) + "-01";
  });
  function key(e: KeyboardEvent, d: string) {
    const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[e.key];
    if (!step) return;
    e.preventDefault();
    const to = add(d, step);
    if (to.slice(0, 7) !== month.slice(0, 7)) month = to.slice(0, 7) + "-01";
    over = to;
    setTimeout(() => box?.querySelector<HTMLElement>(`[data-d="${to}"]`)?.focus());
  }
  // One stop for Tab, the arrows lead on: at what is picked, or the first day one can take.
  const stop = $derived.by(() => {
    const here = grid.filter((d) => d.slice(0, 7) === month.slice(0, 7) && !(min && d < min));
    return [over, last, first].find((d) => here.includes(d)) ?? here[0];
  });
  const says = (d: string) => {
    const m = marks[d];
    return [`${dayName(d)}, ${longDay(d)}`, m?.free, m?.own && t("da bist du schon weg", "you are away already"), m?.who?.length && t(`weg: ${list(m.who)}`, `away: ${list(m.who)}`)].filter(Boolean).join(", ");
  };
</script>

<div class="p" bind:this={box}>
  <div class="m" role="group" aria-label={t("Monat", "Month")} bind:this={strip}>
    {#each months as m (m)}<button type="button" data-m={m} class:on={m === month} aria-pressed={m === month} onclick={() => (month = m)}>{m === month ? `${monthName(m)} ${m.slice(0, 4)}` : monthName(m, "short") + (m.slice(5, 7) === "01" ? ` ${m.slice(0, 4)}` : "")}</button>{/each}
  </div>
  <div class="g" role="group" aria-label={t("Tage, weiter mit den Pfeiltasten", "Days, on with the arrow keys")}>
    {#each weekLetters as l, i (week[i])}<small aria-hidden="true">{l}</small>{/each}
    {#each grid as d (d)}
      {@const m = marks[d]}
      <button
        type="button"
        data-d={d}
        tabindex={d === stop ? 0 : -1}
        class:out={d.slice(0, 7) !== month.slice(0, 7)}
        class:rest={weekday(d) === 0 || weekday(d) === 6 || !!m?.free}
        class:own={m?.own}
        class:in={!!first && d >= first && d <= end}
        class:a={d === first}
        class:z={d === end}
        disabled={!!min && d < min}
        aria-pressed={!!first && d >= first && d <= end}
        aria-label={says(d)}
        title={m?.free || (m?.who?.length ? t(`Weg: ${list(m.who)}`, `Away: ${list(m.who)}`) : undefined)}
        onclick={() => press(d)}
        onkeydown={(e) => key(e, d)}
        onpointerenter={() => first && !last && d > first && (over = d)}
      >
        <span>{+d.slice(8)}</span>
        {#if m?.who?.length}<i class="who">{#each m.who.slice(0, 3) as _, i (i)}<i></i>{/each}</i>{/if}
      </button>
    {/each}
  </div>
  <!-- It stays once something is picked, and is as tall in every month: nothing below jumps. -->
  {#if whole}<div class="w" role="group" aria-label={t("Eine ganze Woche", "A whole week")}>
    <span aria-hidden="true">{t("Ganze Woche", "Whole week")}</span>
    {#each weeks as [a, z] (a)}<button type="button" class="chip" class:on={first === a && last === z} aria-pressed={first === a && last === z} aria-label={span(a, z)} onclick={() => ((first = a), (last = z))}>{t(`${+a.slice(8)}.–${+z.slice(8)}.`, `${+a.slice(8)}–${+z.slice(8)}`)}</button>{/each}
  </div>{/if}
</div>

<style>
  .m {
    display: flex;
    gap: 2px;
    overflow-x: auto;
    margin-bottom: 10px;
    scrollbar-width: none;
    mask-image: linear-gradient(90deg, #000 calc(100% - 32px), transparent);
  }
  .m button {
    flex: none;
    min-height: 36px;
    padding: 0 11px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .m button:hover {
    background: var(--tint2);
  }
  .m .on {
    background: var(--field);
    color: var(--ink);
    font-size: var(--t-body);
    font-weight: 600;
  }
  .w {
    display: grid;
    grid-template: auto var(--h-m) / repeat(5, minmax(0, 1fr));
    gap: 6px;
    margin-top: 12px;
  }
  .w .chip {
    justify-content: center;
    padding: 4px 0;
    white-space: nowrap;
  }
  .w span {
    grid-column: 1 / -1;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .g {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    row-gap: 3px;
  }
  small {
    padding-bottom: 4px;
    color: var(--mute);
    font-size: var(--t-micro);
    text-align: center;
  }
  .g button {
    position: relative;
    display: grid;
    place-items: center;
    height: 42px;
    padding: 0;
    border: 0;
    background: none;
    font-variant-numeric: tabular-nums;
  }
  .g button span {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    transition: background var(--d1) var(--ease);
  }
  .g button:not(:disabled):hover span {
    background: var(--tint2);
  }
  .rest {
    color: var(--mute);
  }
  .out {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .own span {
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .in {
    background: color-mix(in oklch, var(--ink) 9%, transparent) !important;
  }
  .in.a {
    border-radius: 99px 0 0 99px;
  }
  .in.z {
    border-radius: 0 99px 99px 0;
  }
  .in.a.z {
    background: none !important;
  }
  .g :is(.a, .z).in span {
    background: var(--ink) !important;
    color: var(--bg-page);
  }
  .who {
    position: absolute;
    bottom: 3px;
    display: flex;
    gap: 2px;
  }
  .who i {
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--g1);
  }
</style>
