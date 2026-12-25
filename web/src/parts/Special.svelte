<script lang="ts">
  // For what the company gives paid days off, and how many. The usual ones
  // stand here already, so nobody has to fill anything in.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  import type { Rules } from "../api.ts";
  import { occasion, occasions } from "../words.ts";
  type Gift = Rules["settings"]["special"][number];
  let { gifts, busy, keep }: { gifts: Gift[]; busy: boolean; keep: (l: Gift[]) => void } = $props();
  let name = $state("");
  const change = (id: string, n: number) => keep(gifts.map((g) => (g.id === id ? { ...g, days: n } : g)));
  const add = () => (keep([...gifts, { id: "", name: name.trim(), days: 1 }]), (name = ""));
</script>

<section class="card" id="special">
  <h2 class="ct"><Icon name="spark" />{t("Freie Tage für besondere Anlässe", "Days off for special occasions")}</h2>
  <p class="says small">{t("Wer sich dafür so viele Tage nimmt, bekommt sie sofort, bezahlt und ohne Urlaub zu verbrauchen. Über mehr entscheidet die Leitung.", "Whoever takes this many days for it gets them at once, paid and without using up leave. The lead decides on more.")}</p>
  <ul>
    {#each gifts as g (g.id)}
      <li>
        <span>{occasion(g)}</span>
        <div class="n" role="group" aria-label={occasion(g)}>
          <button class="b round" disabled={busy || !g.days} aria-label={t("Einen Tag weniger", "One day less")} onclick={() => change(g.id, g.days - 1)}>−</button>
          <b aria-live="polite">{g.days || t("fragt", "asks")}</b>
          <button class="b round" disabled={busy || g.days >= 30} aria-label={t("Einen Tag mehr", "One day more")} onclick={() => change(g.id, g.days + 1)}>+</button>
        </div>
        {#if !occasions[g.id]}<button class="b q round" disabled={busy} aria-label={t(`${occasion(g)} weg`, `Remove ${occasion(g)}`)} onclick={() => keep(gifts.filter((x) => x !== g))}><Icon name="x" size={12} /></button>{:else}<i></i>{/if}
      </li>
    {/each}
  </ul>
  <form onsubmit={(e) => (e.preventDefault(), add())}><input class="in" bind:value={name} placeholder={t("Etwas Eigenes, zum Beispiel Einschulung", "Something of your own, such as a first day at school")} aria-label={t("Anlass", "Occasion")} /><button class="b" disabled={!name.trim() || busy}>{t("Dazu", "Add")}</button></form>
</section>

<style>
  ul {
    display: grid;
    gap: 8px;
    margin: 14px 0;
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 32px;
    align-items: center;
    gap: 10px;
  }
  .n {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .n b {
    min-width: 2.75rem;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
  }
  form .b {
    height: 40px;
  }
</style>
