<script lang="ts">
  // The answer to what someone asked who looks after people: a sentence to
  // them, and with one tick a rule for everyone.
  import { Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  let { id, name, words, onclose, ondone }: { id: string; name: string; /** What they asked. */ words: string; onclose: () => void; ondone?: () => void } = $props();
  let answer = $state(""), keep = $state(false);
  // svelte-ignore state_referenced_locally
  let rule = $state(words);
  const doing = new Doing();
  const say = () =>
    doing.do(async () => {
      await api.answerQuestion({ id, answer, rule: keep ? rule : undefined });
      tell(keep ? t("Beantwortet, und ab jetzt eine Hausregel.", "Answered, and a house rule from now on.") : t("Die Antwort ist unterwegs.", "The answer is on its way."), { undo: true });
      onclose();
      ondone?.();
    }, true);
</script>

<form class="stack" onsubmit={(e) => (e.preventDefault(), say())}>
  <!-- svelte-ignore a11y_autofocus -->
  <label class="field"><span>{t(`Deine Antwort an ${first(name)}`, `Your answer to ${first(name)}`)}</span><textarea rows="3" bind:value={answer} autofocus></textarea></label>
  <label class="check"><input type="checkbox" bind:checked={keep} /><span>{t("Gilt für alle: als Hausregel behalten", "Holds for everyone: keep it as a house rule")}</span></label>
  {#if keep}<label class="field"><span>{t("Die Frage, ohne Persönliches. Wer gefragt hat, steht nicht dabei.", "The question, without anything personal. It does not say who asked.")}</span><input bind:value={rule} maxlength="300" /></label>{/if}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  <div class="acts"><button class="b p l" disabled={doing.now || !answer.trim() || (keep && !rule.trim())}>{t("Antworten", "Answer")}</button><button type="button" class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button></div>
</form>
