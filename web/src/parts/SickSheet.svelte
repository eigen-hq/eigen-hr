<script lang="ts">
  // "I am ill" in one press. Nobody asks what someone has.
  import { Doing, first as firstName, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { add, iso } from "../words.ts";
  let { person, name = "", onclose, ondone }: { person?: string; name?: string; onclose: () => void; ondone?: () => void } = $props();
  const today = iso(new Date());
  let since = $state(today), until = $state(""), note = $state(""), half = $state(false);
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      await api.saySick({ person, first: since, last: until || undefined, half: half && since === today, doctorTo: note || undefined });
      tell(person ? t("Eingetragen.", "Entered.") : t("Gute Besserung. Ich habe Bescheid gesagt.", "Get well soon. I have told them."), { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={person ? t(`${firstName(name)} ist krank`, `${firstName(name)} is ill`) : t("Du bist krank", "You are ill")} {onclose}>
  <div class="stack">
    <p class="says">{person ? t("Was jemand hat, trägst du nirgends ein, und niemand sonst sieht den Grund.", "What someone has is entered nowhere, and nobody else sees the reason.") : t("Leg dich hin. Wer dich vertritt, erfährt nur, dass du nicht da bist. Was du hast, will hier niemand wissen.", "Lie down. Whoever covers for you only hears that you are away. Nobody here wants to know what you have.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    <div class="seg" role="radiogroup" aria-label={t("Seit wann", "Since when")}>
      <button type="button" role="radio" aria-checked={since === today && !half} onclick={() => ((since = today), (half = false))}>{t("Seit heute", "Since today")}</button>
      <button type="button" role="radio" aria-checked={since === today && half} onclick={() => ((since = today), (half = true))}>{t("Heute früher weg", "Leaving early today")}</button>
      <button type="button" role="radio" aria-checked={since === add(today, -1)} onclick={() => ((since = add(today, -1)), (half = false))}>{t("Seit gestern", "Since yesterday")}</button>
    </div>
    <details>
      <summary>{t("Ich weiß schon mehr", "I know more already")}</summary>
      <div class="pair">
        <label class="field"><span>{t("Seit", "Since")}</span><input type="date" bind:value={since} max={today} /></label>
        <label class="field"><span>{t("Voraussichtlich bis", "Probably until")}</span><input type="date" bind:value={until} min={since} /></label>
        <label class="field"><span>{t("Krankgeschrieben bis", "Signed off until")}</span><input type="date" bind:value={note} min={since} /></label>
      </div>
    </details>
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now} onclick={save}>{person ? t("Eintragen", "Enter it") : t("Krank melden", "Say I am ill")}</button>
    <button class="b q l" onclick={onclose}>{t("Doch nicht", "Not after all")}</button>
  {/snippet}
</Sheet>

<style>
  summary {
    width: fit-content;
    color: var(--t2);
    cursor: pointer;
  }
  .pair {
    margin-top: 12px;
  }
</style>
