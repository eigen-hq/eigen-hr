<script lang="ts">
  // The questions to think about before a talk, kept while one writes. They are
  // put into the fields once, so what comes back does not get under anybody's
  // fingers.
  import { Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import type { api } from "../api.ts";
  type Said = NonNullable<Awaited<ReturnType<typeof api.getOneOnOne>>["mine"]>;
  let { asks, start, other, own, reads, keep, kept = $bindable("") }: {
    asks: readonly (readonly ["well" | "change" | "next", string])[];
    start?: Said;
    other: string;
    /** Who reads it while the other one may not, and when they may. */
    own: string;
    reads: string;
    keep: (x: Said) => Promise<unknown>;
    kept?: string;
  } = $props();
  // svelte-ignore state_referenced_locally
  let mind = $state({ well: start?.well ?? "", change: start?.change ?? "", next: start?.next ?? "", shared: !!start?.shared }), later: ReturnType<typeof setTimeout> | undefined;
  const doing = new Doing();
  async function save() {
    clearTimeout(later);
    later = undefined;
    try {
      await keep({ ...mind });
      doing.fault = undefined;
      kept = t("Gemerkt", "Kept");
    } catch (e) {
      kept = "";
      await doing.do(() => Promise.reject(e), true);
    }
  }
  const typed = () => ((kept = ""), clearTimeout(later), (later = setTimeout(save, 900)));
  $effect(() => () => void (later && save()));
</script>

<div class="stack asks">
  {#each asks as [k, q] (k)}<label class="field"><span>{q}</span><textarea rows="2" bind:value={mind[k]} oninput={typed}></textarea></label>{/each}
</div>
<div class="sw-row"><div><b>{t(`${other} darf es vorher lesen`, `${other} may read it before`)}</b><small>{mind.shared ? reads : own}</small></div><button type="button" class="sw" role="switch" aria-checked={mind.shared} aria-label={t(`${other} darf es vorher lesen`, `${other} may read it before`)} onclick={() => ((mind.shared = !mind.shared), void save())}></button></div>
{#if doing.fault}<Fault fault={doing.fault} small />{/if}

<style>
  .asks {
    gap: 18px;
  }
  .asks textarea {
    min-height: 68px;
  }
  .sw-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 20px;
    margin-top: 20px;
  }
  .sw-row > div {
    display: grid;
    gap: 2px;
  }
  .sw-row b {
    font-weight: 500;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
  }
</style>
