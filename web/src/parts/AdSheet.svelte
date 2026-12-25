<script lang="ts">
  // The ad as plain text for the employment agency and other boards.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { id, onclose }: { id: string; onclose: () => void } = $props();
  const ad = data(() => api.getJobText({ id }), ["jobs"]);
  let box = $state<HTMLTextAreaElement>();
  const copy = async () => {
    box?.select();
    await navigator.clipboard.writeText(ad.value?.text ?? "");
    tell(t("Kopiert. Jetzt nur noch einfügen.", "Copied. Now just paste it."));
  };
</script>

<Sheet wide title={t("Für die Arbeitsagentur und andere Börsen", "For the employment agency and other boards")} {onclose}>
  <div class="stack">
    <p class="says">{t("Bei der Arbeitsagentur kostet eine Anzeige nichts. Alles, wonach dort gefragt wird, steht hier, mit dem Link zum Bewerben.", "An ad at the employment agency costs nothing. Everything they ask for stands here, with the link to apply.")}</p>
    {#if ad.fault}<Fault fault={ad.fault} small />{/if}
    <textarea class="in" readonly bind:this={box} value={ad.value?.text ?? ""} aria-label={t("Der Text der Anzeige", "The text of the ad")}></textarea>
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!ad.value} onclick={copy}><Icon name="copy" size={14} />{t("Text kopieren", "Copy the text")}</button>
    <a class="b l" href="https://www.arbeitsagentur.de/unternehmen/arbeitskraefte/stellenangebot-melden" target="_blank" rel="noreferrer">{t("Zur Arbeitsagentur", "To the agency")}</a>
  {/snippet}
</Sheet>

<style>
  textarea {
    height: min(52vh, 460px);
    padding: 14px 16px;
    line-height: 1.5;
    resize: none;
  }
</style>
