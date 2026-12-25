<script lang="ts">
  // Who opened somebody's file. The person it is about reads the days and
  // what was opened, who looks after people the names as well.
  import { data, first, list, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { longDay, monthName } from "../words.ts";
  let { id, name = "", onclose }: { id: string; name?: string; onclose: () => void } = $props();
  const looks = data(() => api.listLooks({ person: id }));
  const l = $derived(looks.value?.looks);
  /** The last twelve months, each with the number of days somebody looked. */
  const year = $derived.by(() => {
    const now = new Date(), days = [...new Set((l ?? []).map((x) => x.day))];
    return Array.from({ length: 12 }, (_, i) => {
      const m = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 11 + i, 15)).toISOString().slice(0, 7);
      return { m, n: days.filter((d) => d.startsWith(m)).length };
    });
  });
  const most = $derived(Math.max(1, ...year.map((x) => x.n)));
</script>

<Sheet title={name ? t(`Wer in die Akte von ${first(name)} gesehen hat`, `Who looked into ${first(name)}'s file`) : t("Wer deine Akte geöffnet hat", "Who opened your file")} {onclose}>
  {#if looks.fault}<Fault fault={looks.fault} small />
  {:else if !l}<div class="wait tall"></div>
  {:else}
    <div class="stack">
      <p class="says">{name
          ? t("Gehalt, Krankheit und Abmahnungen sehen nur wenige, und jeder Blick hinterlässt hier eine Spur, ein Jahr lang.", "Few people see pay, sickness and warnings, and every look leaves a trace here for a year.")
          : t("Deine ganze Akte öffnen nur Menschen, die sich um das Personal kümmern. Hier steht jeder Tag im letzten Jahr, an dem das so war.", "Only people who look after people can open your whole file. Here is every day in the last year on which that happened.")}</p>
      {#if l.length}
        <div class="year" aria-hidden="true">{#each year as x (x.m)}<span><i class:none={!x.n} style:height="{(x.n / most) * 100}%"></i><small>{monthName(x.m, "short").slice(0, 1)}</small></span>{/each}</div>
        <ul>{#each l as x (x.day + x.by)}<li><b>{longDay(x.day)}</b><span>{[x.by, list(x.what)].filter(Boolean).join(": ")}</span></li>{/each}</ul>
        {#if !name}<p class="says small">{t("Kommt dir etwas merkwürdig vor, frag nach. Sie müssen dir sagen, wofür das nötig war.", "If something looks odd to you, ask. They have to tell you what it was needed for.")}</p>{/if}
      {:else}<Empty title={t("Niemand", "Nobody")} text={t("Im letzten Jahr hat niemand hineingesehen.", "Nobody has looked in during the last year.")} />{/if}
    </div>
  {/if}
</Sheet>

<style>
  .tall {
    height: 260px;
  }
  .year {
    display: grid;
    grid-template-columns: repeat(12, 1fr);
    gap: 6px;
    height: 72px;
  }
  .year span {
    display: grid;
    grid-template-rows: 1fr auto;
    justify-items: center;
    align-items: end;
    gap: 4px;
  }
  .year i {
    width: 100%;
    max-width: 22px;
    min-height: 3px;
    border-radius: 4px;
    background: var(--ink);
  }
  .year i.none {
    background: var(--field);
  }
  .year small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 2px 16px;
    padding: 9px 0;
    border-bottom: 1px solid var(--field);
  }
  li:last-child {
    border-bottom: 0;
  }
  li span {
    color: var(--t2);
  }
</style>
