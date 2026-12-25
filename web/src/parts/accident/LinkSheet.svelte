<script lang="ts">
  // Somebody is sick soon after an accident: one question, never a guess.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../../api.ts";
  let { id, asks, onclose, ondone }: { id: string; asks: string; onclose: () => void; ondone?: () => void } = $props();
  const doing = new Doing();
  const say = (yes: boolean) =>
    doing.do(async () => {
      await api.linkAccident({ id, yes });
      tell(yes ? t("Danke. Um das Melden kümmern wir uns.", "Thank you. We look after reporting it.") : t("Danke, dann ist alles klar.", "Thank you, then all is settled."), { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={asks} {onclose}>
  <div class="stack">
    <p class="says">{t("Die Krankmeldung ist eingetragen. Kommt sie von dem Unfall, zahlt die Unfallversicherung die Behandlung, und dauert es länger, muss die Firma den Unfall melden.", "The sickness is entered. If it comes from the accident, the accident insurance pays for the treatment, and if it takes longer the company has to report it.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b l" disabled={doing.now} onclick={() => say(true)}>{t("Ja, davon", "Yes, from that")}</button>
    <button class="b l" disabled={doing.now} onclick={() => say(false)}>{t("Nein", "No")}</button>
    <button class="b q l" onclick={onclose}>{t("Weiß ich nicht", "I do not know")}</button>
  {/snippet}
</Sheet>
