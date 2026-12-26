<script lang="ts">
  // "Are there enough of us next week?" Five days, how many are there on each,
  // and who is not. Nobody has to count light on a calendar.
  import Icon from "@cell/ui/Icon.svelte";
  import { first, t } from "@cell/app";
  import type { NextWeek } from "../nextweek.svelte.ts";
  import { dayName, holiday } from "../words.ts";
  let { next }: { next: NextWeek } = $props();
  const why = (x: NextWeek["days"][number]["away"][number]) => [x.asked && t("angefragt", "asked for"), x.open && t("Ende offen", "end open"), x.part === "morning" ? t("vormittags", "morning") : x.part === "afternoon" && t("nachmittags", "afternoon")].filter(Boolean).join(", ");
</script>

{#if next.on}
  <section class="card">
    <h2 class="ct"><Icon name="team" />{t("Nächste Woche", "Next week")}</h2>
    <ol style:--n={next.days.length}>
      {#each next.days as d (d.day)}
        <li>
          <p><b>{dayName(d.day)}</b> <small>{+d.day.slice(8)}.{+d.day.slice(5, 7)}.</small></p>
          {#if !d.of}<p class="n t2">{holiday(d.feast) || t("Niemand arbeitet", "Nobody works")}</p>
          {:else}
            <p class="n">{d.least === d.here ? t(`${d.here} von ${d.of} da`, `${d.here} of ${d.of} here`) : t(`${d.least} bis ${d.here} von ${d.of} da`, `${d.least} to ${d.here} of ${d.of} here`)}</p>
            <i class="track" aria-hidden="true"><i style:width="{(d.least / d.of) * 100}%"></i><i class="maybe" style:width="{((d.here - d.least) / d.of) * 100}%"></i></i>
            {#if d.away.length}<ul>{#each d.away.slice(0, d.away.length > 5 ? 4 : 5) as x (x.person)}<li>{first(x.name)}{#if why(x)}<small>, {why(x)}</small>{/if}</li>{/each}{#if d.away.length > 5}<li><small>{t(`und ${d.away.length - 4} weitere`, `and ${d.away.length - 4} more`)}</small></li>{/if}</ul>{/if}
          {/if}
        </li>
      {/each}
    </ol>
  </section>
{/if}

<style>
  ol {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 20px;
    margin-top: 14px;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .n {
    margin-top: 2px;
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  .track {
    display: flex;
    gap: 2px;
    height: 6px;
    margin: 8px 0 10px;
    border-radius: 99px;
    overflow: hidden;
    background: var(--field);
  }
  .track i {
    background: var(--g1);
    transition: width var(--d2) var(--ease);
  }
  .track .maybe {
    opacity: 0.35;
  }
  ul li {
    overflow-wrap: anywhere;
  }
  @media (max-width: 45em) {
    ol {
      grid-template-columns: none;
      gap: 14px;
    }
    ol > li {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 0 12px;
    }
    .n {
      margin: 0;
    }
    .track,
    ul {
      grid-column: 1 / -1;
    }
    .track {
      margin: 6px 0 4px;
    }
    ul {
      display: flex;
      flex-wrap: wrap;
      gap: 2px 14px;
    }
  }
</style>
