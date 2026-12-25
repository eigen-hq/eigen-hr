<script lang="ts">
  // Someone leaves: who said so decides on the last day, and the law does
  // the counting. Notice itself only holds on paper.
  import { Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { days, iso, longDay } from "../words.ts";
  let { id, name, onclose, ondone }: { id: string; name: string; onclose: () => void; ondone: () => void } = $props();
  let by = $state<"person" | "company" | "">("person"), arrives = $state(iso(new Date())), last = $state(""), allowed = $state(false);
  let seen = $state.raw<Awaited<ReturnType<typeof api.lookAtLeaving>>>(), n = 0;
  const doing = new Doing(), looking = new Doing();
  $effect(() => {
    const ask = { person: id, by: by || undefined, arrives: by ? arrives : undefined, last: last || undefined, allowed: allowed || undefined };
    if (!by && !last) return void (seen = undefined);
    const mine = ++n;
    api.lookAtLeaving(ask).then(
      (v) => mine === n && ((seen = v), (looking.fault = undefined)),
      (e) => mine === n && ((seen = undefined), (looking.fault = e)),
    );
  });
  const save = () =>
    doing.do(async () => {
      const { says } = await api.endJob({ person: id, by: by || undefined, arrives: by ? arrives : undefined, last: last || undefined, allowed: allowed || undefined });
      tell(says || t("Eingetragen. Was bis dahin zu tun ist, steht in der Akte.", "Entered. What to do until then stands in the file."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={t(`${first(name)} verlässt uns`, `${first(name)} is leaving`)} {onclose}>
  <div class="stack">
    <div class="seg" role="radiogroup" aria-label={t("Wer hat gekündigt?", "Who gave notice?")}>
      <button role="radio" aria-checked={by === "person"} onclick={() => ((by = "person"), (last = ""))}>{t("Hat gekündigt", "Gave notice")}</button>
      <button role="radio" aria-checked={by === "company"} onclick={() => ((by = "company"), (last = ""))}>{t("Wir kündigen", "We give notice")}</button>
      <button role="radio" aria-checked={by === ""} onclick={() => (by = "")}>{t("Gemeinsam", "Both agree")}</button>
    </div>
    <div class="pair">
      {#if by}<label class="field"><span>{by === "person" ? t("Kündigung kam an am", "The notice arrived on") : t("Kündigung kommt an am", "The notice arrives on")}</span><input type="date" bind:value={arrives} /></label>{/if}
      <label class="field"><span>{by ? t("Anderer letzter Tag, wenn vereinbart", "Another last day, if agreed") : t("Letzter Tag", "Last day")}</span><input type="date" bind:value={last} /></label>
    </div>
    <div class="out" aria-live="polite">
      {#if looking.fault}<Fault fault={looking.fault} small />
        {#if looking.fault.code === "protected"}<label class="check"><input type="checkbox" bind:checked={allowed} /><span>{t("Die Behörde hat der Kündigung schriftlich zugestimmt", "The authority has allowed the notice in writing")}</span></label>{/if}
      {:else if seen}
        <p class="t-title">{t(`Der letzte Tag ist der ${longDay(seen.last)}.`, `The last day is ${longDay(seen.last)}.`)}</p>
        <p class="says">{seen.leave > 0 ? t(`Bis dahin sind noch ${days(seen.leave)} Urlaub übrig. Was nicht genommen wird, muss ausgezahlt werden.`, `${days(seen.leave)} of leave are left until then. What is not taken has to be paid out.`) : t("Urlaub ist keiner mehr offen.", "No leave is open.")}{#if seen.going && seen.lapses}{" "}{t(`Dazu kommen ${days(seen.going)} aus dem letzten Jahr, aber nur bis zum ${longDay(seen.lapses)}. Danach verfallen sie.`, `${days(seen.going)} from last year come on top, but only until ${longDay(seen.lapses)}. After that they lapse.`)}{/if}</p>
        {#if by === "company"}<p class="says">{t("Die Kündigung gilt nur auf Papier mit Unterschrift von Hand, und sie muss wirklich angekommen sein. Bei mehr als zehn Mitarbeitenden braucht sie nach sechs Monaten einen Grund. Sprich vorher mit jemandem, der sich im Arbeitsrecht auskennt.", "Notice only holds on paper, signed by hand, and it has to have really arrived. With more than ten staff it needs a reason after six months. Talk to someone who knows labour law first.")}{#if seen.court}{" "}{t(`Klagen kann ${first(name)} bis zum ${longDay(seen.court)}.`, `${first(name)} can go to court until ${longDay(seen.court)}.`)}{/if}</p>
        {:else}<p class="says">{t("Auch das gilt nur auf Papier mit Unterschrift. Heb das Original gut auf.", "This too only holds on paper with a signature. Keep the original safe.")}</p>{/if}
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!seen || doing.now} onclick={save}>{t("Eintragen und alles planen", "Enter it and plan everything")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .out {
    display: grid;
    gap: 10px;
    min-height: 120px;
    align-content: start;
  }
</style>
