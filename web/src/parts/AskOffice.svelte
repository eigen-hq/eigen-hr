<script lang="ts">
  // A question to the payroll office. It is written already; one reads it,
  // changes a word if need be, and sends it.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { month, person, ask, to, onclose, ondone }: { month: string; person?: string; ask: string; to: string; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let words = $state(ask);
  const doing = new Doing();
  const send = () =>
    doing.do(async () => {
      // Left as it was, it goes in the language the payroll office is written to in.
      await api.askPayrollOffice({ month, person, words: words.trim() === ask.trim() ? undefined : words.trim() });
      tell(t(`Ist unterwegs an ${to}.`, `On its way to ${to}.`));
      onclose();
      ondone();
    }, true);
</script>

<Sheet title={t("Beim Lohnbüro nachfragen", "Ask the payroll office")} {onclose}>
  <div class="stack">
    {#if to}
      <label class="field"><span>{t(`An ${to}`, `To ${to}`)}</span><textarea rows="6" bind:value={words}></textarea></label>
      <p class="says small">{t("Gruß und Name kommen von selbst dazu, und ein Link, über den die neue Abrechnung direkt hier ankommt.", "Greeting and name are added, and a link by which the new payslip arrives right here.")}</p>
    {:else}
      <p class="says">{t("Ich weiß noch nicht, wer euren Lohn abrechnet. Trag die Mailadresse einmal ein, dann geht das von hier aus.", "I do not know yet who runs your payroll. Enter the mail address once and this works from here.")}</p>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if to}<button class="b p l" disabled={doing.now || !words.trim()} onclick={send}><Icon name="mail" size={14} />{t("Fragen", "Ask")}</button>
    {:else}<a class="b p l" href="/settings#payroll">{t("Adresse eintragen", "Enter the address")}</a>{/if}
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>
