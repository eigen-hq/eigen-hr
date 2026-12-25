<script lang="ts">
  // Everything about someone to take along: what is in it, and one button.
  import { data, first, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { count } from "../words.ts";
  let { id, applicant, mine, left, onclose }: { id?: string; applicant?: string; mine: boolean; left: boolean; onclose: () => void } = $props();
  const box = data(() => api.exportPerson(applicant ? { applicant } : { person: id }));
  const b = $derived(box.value);
  const who = $derived(first(b?.name ?? ""));
</script>

<Sheet title={mine ? t("Alles über dich, zum Mitnehmen", "Everything about you, to take along") : t(`Alles über ${who}, zum Mitgeben`, `Everything about ${who}, to hand over`)} {onclose}>
  <div class="stack">
    {#if box.fault}<Fault fault={box.fault} small />{/if}
    <p class="says">{t("Eine Datei mit einer Seite zum Lesen, allen Dokumenten und allem noch einmal so, dass andere Programme es verstehen.", "One file with a page to read, all papers, and all of it again in a form other programs understand.")}</p>
    <ul class="what" aria-busy={!b}>
      {#each b?.items ?? [] as x (x.title)}<li><span>{x.title}</span><b>{x.count}</b></li>{/each}
    </ul>
    {#if !mine}<p class="says small">{left
          ? t(`Fragt jemand, was ihr gespeichert habt, muss binnen eines Monats eine Antwort da sein. Diese Datei ist die Antwort. Vergewissere dich, dass wirklich ${who} fragt.`, `Whoever wants to know what you keep about them has to get an answer within a month. This file is the answer. Make sure it is really ${who} who asks.`)
          : t(`Darin stehen auch Gehalt und Krankheit. Gib sie nur ${who} selbst.`, `It holds pay and sickness too. Give it to ${who} only.`)}</p>{/if}
  </div>
  {#snippet foot()}<a class="b p l" class:off={!b} href={b?.url} download onclick={() => setTimeout(onclose, 300)}>{t("Herunterladen", "Download")}</a>{#if b?.files}<span class="says small">{t(`mit ${count(b.files, { de: "Dokument", en: "paper" }, { de: "Dokumenten", en: "papers" })}`, `with ${count(b.files, { de: "Dokument", en: "paper" }, { de: "Dokumenten", en: "papers" })}`)}</span>{/if}{/snippet}
</Sheet>

<style>
  .what {
    min-height: 200px;
    padding: 6px 14px;
    border-radius: var(--r-sm);
    background: var(--field);
  }
  .what li {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 9px 0;
    border-bottom: 1px solid var(--field);
  }
  .what li:last-child {
    border-bottom: 0;
  }
  .what b {
    font-variant-numeric: tabular-nums;
  }
  .off {
    pointer-events: none;
    opacity: 0.5;
  }
</style>
