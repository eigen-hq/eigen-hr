<script lang="ts">
  // The way to a confirmation from someone's file, and the ones that wait
  // for a yes.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, day, t, type Me } from "@cell/app";
  import { api } from "../api.ts";
  import WantSheet from "./WantSheet.svelte";
  let { me, id, name, leaves }: { me: Me; id: string; name: string; leaves: boolean } = $props();
  const open = data(async () => (await api.listConfirmations({ person: id })).confirmations, ["confirmations"]);
  let want = $state(false);
</script>

{#if open.value?.length}
  <div class="rows">
    {#each open.value as c (c.id)}<a class="row" href="/confirmations/{c.id}"><Icon name="clock" size={16} /><span class="mid"><b class="cut">{c.title}</b><small>{t(`Gefragt ${day(c.asked!)}`, `Asked for ${day(c.asked!)}`)}</small></span><span class="tag">{t("wartet auf ein Ja", "waits for a yes")}</span></a>{/each}
  </div>
{/if}
<div class="more"><p class="says small">{id === me.more.id ? t("Etwas für Vermieter, Bank, Visum oder Kita?", "Something for a landlord, a bank, a visa or a nursery?") : t("Für Vermieter, Bank, Visum oder Kita:", "For a landlord, a bank, a visa or a nursery:")}</p><button class="b l" onclick={() => (want = true)}>{t("Bescheinigung", "Get a confirmation")}</button></div>
{#if want}<WantSheet {me} person={id} {name} {leaves} onclose={() => (want = false)} />{/if}

<style>
  .row .mid {
    display: grid;
  }
  .row > :global(svg) {
    color: var(--t2);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 16px;
    margin-top: 14px;
    padding-top: 14px;
    border-top: 1px solid var(--field);
  }
</style>
