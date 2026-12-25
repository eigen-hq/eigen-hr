<script lang="ts">
  // Who decides when people swap shifts. Only there where a team has a plan.
  import { data, t } from "@cell/app";
  import { api } from "../api.ts";
  let { swaps, busy, keep }: { swaps: string; busy: boolean; keep: (swaps: string) => void } = $props();
  const used = data(async () => (await api.getPlan({}).catch(() => undefined))?.teams.some((x) => x.plans), ["needs"]);
  const name = t("Über einen Schichttausch entscheidet die Leitung", "The lead decides on a swap of shifts");
</script>

{#if used.value}
  <div><p><b>{name}</b><small>{t("Aus: Das Team tauscht selbst, solange Ruhezeit und Stunden passen, und die Leitung erfährt es.", "Off: the team swaps by itself as long as rest and hours fit, and the lead hears of it.")}</small></p><button class="sw" role="switch" aria-checked={swaps === "lead"} aria-label={name} disabled={busy} onclick={() => keep(swaps === "lead" ? "free" : "lead")}></button></div>
{/if}

<style>
  div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 20px;
  }
  small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
</style>
