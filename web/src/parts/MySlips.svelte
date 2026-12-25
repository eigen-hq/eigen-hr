<script lang="ts">
  // Someone's payslips in their file, by month. Where a company does not hand
  // them out this way, there is no card.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, month, t } from "@cell/app";
  import { api } from "../api.ts";
  let { id }: { id: string } = $props();
  const l = data(async () => (await api.listPayslips({ person: id })).slips, ["payslips"]);
  let all = $state(false);
  const shown = $derived(all ? (l.value ?? []) : (l.value ?? []).slice(0, 6));
</script>

{#if l.value?.length}
  <section class="card">
    <h2 class="ct"><Icon name="card" />{t("Abrechnungen", "Payslips")}{#if l.value.length > shown.length}<button class="lk end" onclick={() => (all = true)}>{t(`Alle ${l.value.length}`, `All ${l.value.length}`)}</button>{/if}</h2>
    <div class="rows">
      {#each shown as s (s.id)}<a class="row" href="/payslips/{s.id}"><Icon name="files" size={16} /><span class="mid"><b>{month(s.month)}</b></span>{#if s.again}<span class="tag">{t("berichtigt", "corrected")}</span>{/if}<Icon name="arrow" size={14} /></a>{/each}
    </div>
  </section>
{/if}

<style>
  .row > :global(svg) {
    color: var(--t2);
  }
</style>
