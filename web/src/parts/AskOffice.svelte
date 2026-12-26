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
  let mail = $state("");
  const doing = new Doing();
  const send = () =>
    doing.do(async () => {
      if (!to) await api.namePayroll({ mail: mail.trim() });
      // Left as it was, it goes in the language the payroll office is written to in.
      await api.askPayrollOffice({ month, person, words: words.trim() === ask.trim() ? undefined : words.trim() });
      tell(t(`Ist unterwegs an ${to || mail.trim()}.`, `On its way to ${to || mail.trim()}.`));
      onclose();
      ondone();
    }, true);
</script>

<Sheet title={t("Beim Lohnbüro nachfragen", "Ask the payroll office")} {onclose}>
  <div class="stack">
    {#if !to}<label class="field"><span>{t("Wer rechnet euren Lohn ab? Die Mailadresse merke ich mir.", "Who runs your payroll? I remember the mail address.")}</span><input type="email" autocomplete="off" bind:value={mail} placeholder="lohn@…" /></label>{/if}
    <label class="field"><span>{to ? t(`An ${to}`, `To ${to}`) : t("Die Frage", "The question")}</span><textarea rows="6" bind:value={words}></textarea></label>
    <p class="says small">{t("Gruß und Name kommen von selbst dazu, und ein Link, über den die neue Abrechnung direkt hier ankommt.", "Greeting and name are added, and a link by which the new payslip arrives right here.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !words.trim() || (!to && !/^\S+@\S+\.\S+$/.test(mail.trim()))} onclick={send}><Icon name="mail" size={14} />{t("Fragen", "Ask")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>
