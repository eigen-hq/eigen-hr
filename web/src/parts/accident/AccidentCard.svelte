<script lang="ts">
  // Somebody's accidents, in their file. Without one there is no card.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, t } from "@cell/app";
  import { api } from "../../api.ts";
  import { longDay } from "../../words.ts";
  import { tables } from "./accident.ts";
  let { id }: { id: string } = $props();
  const own = data(() => api.listAccidents({ person: id }), tables);
</script>

{#if own.value?.accidents.length}
  <section class="card">
    <h2 class="ct"><Icon name="shield" />{t("Unfälle bei der Arbeit", "Accidents at work")}</h2>
    <div class="rows">
      {#each own.value.accidents as a (a.id)}<a class="row" href="/accidents/{a.id}"><span class="mid"><b>{longDay(a.day)}{#if a.outside}, {a.name}{/if}</b><small class="cut">{a.what || a.place || (a.way ? t("Auf dem Arbeitsweg", "On the way to or from work") : "")}</small></span>{#if a.reported && !a.outside}<span class="tag">{t("gemeldet", "reported")}</span>{/if}<Icon name="arrow" size={13} /></a>{/each}
    </div>
  </section>
{/if}

<style>
  .mid {
    display: grid;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
  }
</style>
