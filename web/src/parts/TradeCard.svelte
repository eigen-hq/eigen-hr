<script lang="ts">
  // What the company does, among its rules: proofs, briefings and the
  // registration of new people follow from it.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, list, t } from "@cell/app";
  import { api } from "../api.ts";
  import TradeSheet from "./TradeSheet.svelte";
  const look = data(() => api.lookAtTrade({}), ["settings", "briefings"]);
  const chosen = $derived(look.value?.kinds.filter((k) => look.value!.watch.trades.includes(k.key)).map((k, i) => t(k.title, i ? k.title.charAt(0).toLowerCase() + k.title.slice(1) : k.title)) ?? []);
  let open = $state(false);
</script>

{#if look.value}
  <section class="card" id="trade">
    <h2 class="ct"><Icon name="shield" />{t("Eure Branche", "Your trade")}</h2>
    {#if chosen.length}
      <p class="t-title">{list(chosen)}</p>
      <p class="says gap">{t(`Danach richtet sich, um welche Nachweise und Unterweisungen ich mich kümmere.${look.value.atOnce ? " Neue werden vor der ersten Stunde angemeldet, und Verträge unterschreibt ihr auf Papier." : ""}`, `It decides which proofs and briefings I look after.${look.value.atOnce ? " New people are registered before the first hour, and contracts are signed on paper." : ""}`)}</p>
    {:else}<p class="says gap">{t("Je nach Arbeit verlangt das Gesetz Nachweise und Unterweisungen. Wähl eure Branche, dann fehlt nichts, wenn jemand prüft.", "Depending on the work the law asks for proofs and briefings. Pick your trade, and nothing is missing when someone checks.")}</p>{/if}
    <div class="acts"><button class="b l" onclick={() => (open = true)}>{chosen.length ? t("Ändern", "Change") : t("Branche wählen", "Pick your trade")}</button>{#if chosen.length}<a class="b q l" href="/proofs">{t("Zu den Nachweisen", "To the proofs")}</a>{/if}</div>
  </section>
{/if}
{#if open}<TradeSheet onclose={() => (open = false)} ondone={look.again} />{/if}

<style>
  .gap {
    margin: 4px 0 14px;
  }
</style>
