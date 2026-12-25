<script lang="ts">
  // The days one works from home: every week, and this and the next one where
  // they are different. Each press counts at once.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { add, dayName, iso, longDay, monday, quoted, week, weekday } from "../words.ts";
  let { onclose, ondone }: { onclose: () => void; ondone: () => void } = $props();
  const kept = data(() => api.getHomeDays({}), ["homes"]);
  const v = $derived(kept.value);
  const today = iso(new Date()), first = monday(today);
  // Saturday and Sunday are there for who works from home then.
  const cols = $derived(week.filter((n) => n % 6 || v?.weekdays.includes(n) || v?.days.some((d) => weekday(d.day) === n)));
  const at = (day: string) => v!.days.find((d) => d.day === day)?.home ?? v!.weekdays.includes(weekday(day));
  const doing = new Doing();
  const say = (x: Parameters<typeof api.workFromHome>[0]) => doing.do(async () => (kept.set(await api.workFromHome(x)), ondone()), true);
  const always = (n: number) => say({ weekdays: v!.weekdays.includes(n) ? v!.weekdays.filter((x) => x !== n) : [...v!.weekdays, n] });
  const once = (day: string) => say({ [at(day) ? "here" : "home"]: [day] });
  const long = (n: number) => dayName(`2024-01-${String(7 + n).padStart(2, "0")}`);
</script>

<Sheet title={t("Wann arbeitest du zu Hause?", "When do you work from home?")} {onclose}>
  <div class="stack">
    <p class="says">{t("Tipp die Tage an. Dein Team sieht es im Kalender, und Stunden und Urlaub bleiben, wie sie sind.", "Tap the days. Your team sees it in the calendar, and hours and leave stay as they are.")}</p>
    {#if v?.rule}<p class="says pre">{t("Eure Hausregel dazu:", "Your house rule on it:")} {quoted(v.rule)}</p>{/if}
    {#if kept.fault}<Fault fault={kept.fault} again={kept.again} />
    {:else if !v}<div class="wait tall"></div>
    {:else}
      <div class="g" style:--n={cols.length}>
        <span></span>{#each cols as n (n)}<small class="mute" aria-hidden="true">{long(n).slice(0, 2)}</small>{/each}
        <span class="l">{t("Jede Woche", "Every week")}</span>
        {#each cols as n (n)}{@const on = v.weekdays.includes(n)}<button class="d" aria-pressed={on} aria-label={t(`Jeden ${long(n)} zu Hause`, `At home every ${long(n)}`)} disabled={doing.now} onclick={() => always(n)}>{#if on}<Icon name="home" size={16} />{/if}</button>{/each}
        {#each [0, 7] as w (w)}
          <span class="l">{w ? t("Nächste Woche", "Next week") : t("Diese Woche", "This week")}</span>
          {#each cols as n (n)}{@const day = add(first, w + ((n + 6) % 7))}{@const on = day >= today && at(day)}<button class="d" aria-pressed={on} aria-label={t(`${long(n)}, ${longDay(day)}, zu Hause`, `${long(n)}, ${longDay(day)}, at home`)} disabled={doing.now || day < today} onclick={() => once(day)}>{#if on}<Icon name="home" size={16} />{:else}{+day.slice(8)}{/if}</button>{/each}
        {/each}
      </div>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}<button class="b p l" onclick={onclose}>{t("Fertig", "Done")}</button>{/snippet}
</Sheet>

<style>
  .tall {
    height: 180px;
  }
  .pre {
    white-space: pre-line;
  }
  .g {
    display: grid;
    grid-template-columns: minmax(0, 1fr) repeat(var(--n), 2.75rem);
    gap: 6px;
    align-items: center;
  }
  .g > small {
    justify-self: center;
    font-size: var(--t-cap);
  }
  .l {
    font-size: var(--t-sm);
    line-height: 1.3;
  }
  .d {
    display: grid;
    place-items: center;
    height: 44px;
    padding: 0;
    border: 0;
    border-radius: var(--r-md);
    background: var(--field);
    color: var(--t2);
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  .d[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .d:disabled {
    opacity: 1;
  }
  .d:disabled:not([aria-pressed="true"]) {
    color: var(--mute);
  }
</style>
