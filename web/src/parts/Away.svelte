<script lang="ts">
  // The start page opened without a connection: nobody knows yet what waits,
  // but coming, going and being ill can be said all the same (Later).
  import { Doing, later, time, t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  import SickSheet from "./SickSheet.svelte";
  const doing = new Doing();
  let ill = $state(false);
  const last = $derived(later.inputs.findLast((x) => x.op === "startWork" || x.op === "stopWork"));
</script>

<section class="card">
  <h2 class="ct"><Icon name="clock" />{t("Dein Tag", "Your day")}</h2>
  <p class="t-title">{last?.op === "startWork" ? t(`Du arbeitest seit ${time(last.at)} Uhr`, `Working since ${time(last.at)}`) : last ? t(`Aufgehört um ${time(last.at)} Uhr`, `Stopped at ${time(last.at)}`) : t("Gerade ist kein Netz da", "There is no connection right now")}</p>
  <p class="says">{t("Was du hier drückst, zählt ab jetzt. Ich gebe es weiter, sobald wieder Netz da ist.", "What you press here counts from now. I pass it on as soon as there is a connection.")}</p>
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  <div class="acts">
    <button class="b l" class:p={last?.op !== "startWork"} disabled={doing.now} onclick={() => doing.do(() => api.startWork({}))}>{t("Ich fange an", "I am starting")}</button>
    <button class="b l" class:p={last?.op === "startWork"} disabled={doing.now} onclick={() => doing.do(() => api.stopWork({}))}>{t("Feierabend", "Done for today")}</button>
    <button class="b l" onclick={() => (ill = true)}>{t("Ich bin krank", "I am ill")}</button>
  </div>
</section>
{#if ill}<SickSheet onclose={() => (ill = false)} />{/if}
