<script lang="ts">
  // What runs out within a year, the next one first: a trial period, a fixed
  // term, a last day and what somebody once showed.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import type { Overview } from "../api.ts";
  import { iso, longDay } from "../words.ts";
  let { ends }: { ends: Overview["ends"] } = $props();
  let all = $state(false);
  const today = iso(new Date());
  const words = (e: Overview["ends"][number]) => {
    const on = longDay(e.day);
    return e.kind === "job" ? t(`${e.title} am ${on}`, `${e.title} on ${on}`) : e.day < today ? t(`${e.title}, abgelaufen am ${on}`, `${e.title}, ran out on ${on}`) : t(`${e.title} bis ${on}`, `${e.title} to ${on}`);
  };
  const shown = $derived(all ? ends : ends.slice(0, 6));
</script>

<section class="card">
  <h2 class="ct"><Icon name="clock" />{t("Was als Nächstes endet", "What ends next")}{#if ends.length > shown.length}<button class="lk end" onclick={() => (all = true)}>{t(`Alle ${ends.length}`, `All ${ends.length}`)}</button>{/if}</h2>
  <div class="rows">
    {#each shown as e (e.person + e.title)}<a class="row" href="/people/{e.person}"><Avatar name={e.name} size={32} /><span class="mid"><b class="cut">{e.name}</b><small>{words(e)}</small></span></a>{/each}
  </div>
</section>

<style>
  .mid {
    display: grid;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
</style>
