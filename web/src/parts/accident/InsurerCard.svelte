<script lang="ts">
  // The accident insurer among the rules, so that a report has it at hand.
  import Icon from "@cell/ui/Icon.svelte";
  import { t, tell } from "@cell/app";
  import InsurerForm from "./InsurerForm.svelte";
  import { insurers } from "./accident.ts";
  let { insurer = "", number = "", ondone }: { insurer?: string; number?: string; ondone: () => void } = $props();
  let edit = $state(false);
</script>

<section class="card" id="insurer">
  <h2 class="ct"><Icon name="shield" />{t("Unfallversicherung", "Accident insurer")}</h2>
  {#if edit}<InsurerForm known={insurer} {number} ondone={() => ((edit = false), tell(t("Gemerkt.", "Kept."), { undo: true }), ondone())}><button type="button" class="b q l" onclick={() => (edit = false)}>{t("Zurück", "Back")}</button></InsurerForm>
  {:else}
    {#if insurer}<p class="t-title">{insurers.find((x) => x.key === insurer)?.label ?? insurer}</p>{/if}
    <p class="says gap">{number ? t(`Unternehmensnummer ${number}. Steht in jeder Unfallmeldung.`, `Company number ${number}. It stands in every accident report.`) : t("Verletzt sich jemand und fällt länger aus, müsst ihr es dort melden. Name und Nummer stehen auf dem Beitragsbescheid.", "If somebody gets hurt and is away for longer, you have to report it there. The name and the number are on the notice about your contributions.")}</p>
    <div class="acts"><button class="b l" onclick={() => (edit = true)}>{number ? t("Ändern", "Change") : t("Eintragen", "Enter it")}</button><a class="b q l" href="/accidents">{t("Alle Unfälle", "All accidents")}</a></div>
  {/if}
</section>

<style>
  .gap {
    margin: 4px 0 14px;
  }
</style>
