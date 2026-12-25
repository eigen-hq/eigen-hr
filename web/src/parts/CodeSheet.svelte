<script lang="ts">
  // A new PIN for someone at the clock: a code to tell them, and nothing that
  // shows their PIN to anyone.
  import { data, Doing, first, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { person, onclose }: { person: string; onclose: () => void } = $props();
  const staff = data(() => api.listStaff({}), ["people"]);
  const name = $derived(first(staff.value?.people.find((p) => p.id === person)?.name ?? ""));
  let code = $state("");
  const doing = new Doing();
  const get = () => doing.do(async () => void (code = (await api.newClockCode({ person })).code), true);
</script>

<Sheet title={t(`Neue PIN für ${name}`, `A new PIN for ${name}`)} {onclose}>
  <div class="stack">
    {#if code}
      <p class="code" aria-label={code.split("").join(" ")}>{code.slice(0, 3)} {code.slice(3)}</p>
      <p class="says">{t(`Sag ${name} diese Ziffern persönlich. An der Uhr auf den Namen tippen, die Ziffern eingeben, eine neue PIN wählen. Das geht drei Tage lang und einmal.`, `Tell ${name} these digits in person. At the clock: tap the name, type the digits, pick a new PIN. It works for three days and once.`)}</p>
    {:else}
      <p class="says">{t(`Du bekommst sechs Ziffern, die du ${name} sagst. Damit wählt ${name} an der Uhr eine neue PIN. Die alte gilt ab sofort nicht mehr, und niemand außer ${name} kennt die neue.`, `You get six digits to tell ${name}, who picks a new PIN with them at the clock. The old one stops at once, and nobody but ${name} knows the new one.`)}</p>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if code}<button class="b p l" onclick={onclose}>{t("Weitergesagt", "Passed on")}</button>
    {:else}<button class="b p l" disabled={doing.now || !name} onclick={get}>{t("Code holen", "Get the code")}</button><button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}
  {/snippet}
</Sheet>

<style>
  .code {
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: var(--field);
    font-size: 48px;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-align: center;
    font-variant-numeric: tabular-nums;
    user-select: all;
  }
</style>
