<script lang="ts">
  // A paper of one's own words: a letter, a certificate, a note for the file.
  import { Doing, first, go, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { papers } from "../words.ts";
  let { person, name, onclose }: { person: string; name: string; onclose: () => void } = $props();
  let kind = $state("letter"), title = $state(""), words = $state(""), hidden = $state(false);
  const doing = new Doing();
  const run = (f: () => Promise<{ id: string }>) => doing.do(async () => { const p = await f(); onclose(); void go("/papers/" + p.id); }, true);
</script>

<Sheet title={t(`Ein Dokument für ${first(name)}`, `A paper for ${first(name)}`)} {onclose}>
  <div class="stack">
    <div class="acts">
      <button class="chip" disabled={doing.now} onclick={() => run(() => api.draftContract({ person }))}>{t("Vertrag entwerfen", "Draft the contract")}</button>
      <button class="chip" disabled={doing.now} onclick={() => run(() => api.draftReference({ person }))}>{t("Zeugnis entwerfen", "Draft a reference")}</button>
    </div>
    <p class="small t2">{t("Oder selbst schreiben:", "Or write it yourself:")}</p>
    <div class="pair">
      <label class="field"><span>{t("Titel", "Title")}</span><input bind:value={title} data-first /></label>
      <label class="field"><span>{t("Art", "Kind")}</span><select bind:value={kind}>{#each Object.entries(papers).filter(([k]) => k !== "contract") as [k, w] (k)}<option value={k}>{t(w.de, w.en)}</option>{/each}</select></label>
    </div>
    <label class="field"><span>{t("Text", "Text")}</span><textarea rows="8" bind:value={words}></textarea></label>
    <label class="check"><input type="checkbox" bind:checked={hidden} /><span>{t(`Nur für die Akte, ${first(name)} sieht es nicht`, `For the file only, ${first(name)} does not see it`)}</span></label>
    {#if hidden}<p class="small t2">{t("Auf Wunsch darf jeder seine ganze Akte einsehen, auch das hier.", "Everyone may ask to see their whole file, this included.")}</p>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !title.trim() || !words.trim()} onclick={() => run(() => api.keepPaper({ person, kind, title: title.trim(), words, hidden: hidden || undefined }))}>{t("Entwurf ablegen", "Keep the draft")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>
