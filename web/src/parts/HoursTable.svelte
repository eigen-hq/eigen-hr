<script lang="ts">
  // Working time to hand over, such as to customs: whose, from when to when, and one button.
  import { Doing, download, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { add, contracts, iso } from "../words.ts";
  let { person, name, all, onclose }: { person?: string; name?: string; all: boolean; onclose: () => void } = $props();
  const today = iso(new Date());
  // As far back as the law wants these hours kept.
  let whose = $state(""), from = $state(add(today, -730)), to = $state(today), took = $state(false);
  const taking = new Doing();
  const take = () => taking.do(async () => (await download("exportHours", { ...(whose === "all" ? { all: true } : whose ? { kind: whose } : { person }), from, to }), (took = true)));
</script>

<Sheet title={!all ? t("Deine Arbeitszeiten als Tabelle", "Your working time as a table") : t("Arbeitszeiten als Tabelle", "Working time as a table")} {onclose}>
  <div class="stack">
    <p class="says">{all ? t("Für jeden Arbeitstag Beginn, Ende, Pause und Dauer. Warum jemand weg war, steht nicht darin. So eine Liste will der Zoll sehen, vor allem bei Minijobs.", "Begin, end, break and length of every day worked. Why somebody was away is not in it. Customs asks for such a list, above all for mini jobs.") : t("Für jeden Arbeitstag Beginn, Ende, Pause und Dauer. Warum du mal weg warst, steht nicht darin.", "Begin, end, break and length of every day you worked. Why you were away is not in it.")}</p>
    {#if all}
      <label class="field"><span>{t("Von wem?", "Whose?")}</span><select bind:value={whose} data-first>
        <option value="">{name || t("Nur von mir", "Only mine")}</option>
        <option value="all">{t("Von allen", "Everyone's")}</option>
        {#each Object.entries(contracts) as [k, w] (k)}<option value={k}>{t(`Von allen: ${w.de}`, `Everyone's: ${w.en}`)}</option>{/each}
      </select></label>
    {/if}
    <div class="pair">
      <label class="field"><span>{t("Vom", "From")}</span><input type="date" bind:value={from} max={to} required /></label>
      <label class="field"><span>{t("Bis zum", "To")}</span><input type="date" bind:value={to} min={from} max={today} required /></label>
    </div>
    {#if taking.fault}<Fault fault={taking.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={taking.now || !from || !to} onclick={take}>{taking.now ? t("Kommt gleich …", "On its way …") : t("Herunterladen", "Download")}</button>
    {#if took}<span class="says small" role="status">{t("Sie liegt bei deinen Downloads.", "It is in your downloads.")}</span>{/if}
  {/snippet}
</Sheet>
