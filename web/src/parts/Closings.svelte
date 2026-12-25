<script lang="ts">
  // The days on which the company is closed, for everyone to see; who looks
  // after people enters them and takes them back.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, list, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  import { iso, span } from "../words.ts";
  import ClosingSheet from "./ClosingSheet.svelte";
  let { hr, teams, ondone }: { hr: boolean; teams: string[]; ondone: () => void } = $props();
  const all = data(() => api.listClosings({}), ["closings"]);
  const l = $derived(all.value?.closings ?? []);
  let open = $state(false), sure = $state("");
  const doing = new Doing();
  const drop = (id: string) => doing.do(async () => (await api.cancelClosing({ id }), (sure = ""), tell(t("Zurückgenommen. Alle bekommen ihre Tage wieder und eine Mail.", "Taken back. Everyone gets their days back, and a mail.")), all.again(), ondone()));
</script>

{#if l.length || hr}
  <section class="card" id="closing">
    <h2 class="ct"><Icon name="home" />{t("Betriebsferien", "Closing days")}{#if hr && l.length}<button class="lk end" onclick={() => (open = true)}>{t("Noch welche eintragen", "Enter more")}</button>{/if}</h2>
    {#each l as c (c.id)}
      <div class="a">
        <div><b>{c.name || t("Wir haben zu", "We are closed")}</b> <span class="t2">{span(c.first, c.last)}</span>{#if c.teams?.length}<p class="says small">{t(`Nur ${list(c.teams)}`, `Only ${list(c.teams)}`)}</p>{/if}</div>
        {#if hr && sure === c.id}<div class="acts"><button class="b p" disabled={doing.now} onclick={() => drop(c.id!)}>{c.first > iso(new Date()) ? t("Doch öffnen, allen schreiben", "Open after all, write to everyone") : t("Ab heute öffnen, allen schreiben", "Open from today, write to everyone")}</button><button class="b q" onclick={() => (sure = "")}>{t("Behalten", "Keep it")}</button></div>
        {:else if hr}<button class="b" onclick={() => (sure = c.id!)}>{t("Zurücknehmen", "Take back")}</button>{/if}
      </div>
    {:else}
      <div class="a">
        <p class="says">{t("Macht ihr zwischen den Jahren oder im Sommer zu? Sag mir die Tage. Ich trage allen den Urlaub ein, schreibe jedem und sage dir vorher, bei wem es nicht reicht.", "Do you close between the years or in summer? Tell me the days. I enter the leave for everyone, write to each of them, and tell you first who does not have enough.")}</p>
        <button class="b" onclick={() => (open = true)}>{t("Eintragen", "Enter them")}</button>
      </div>
    {/each}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </section>
{/if}
{#if open}<ClosingSheet {teams} onclose={() => (open = false)} ondone={() => (all.again(), ondone())} />{/if}

<style>
  .a {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 20px;
    padding: 8px 0;
  }
  .a > :first-child {
    flex: 1 1 18.75rem;
  }
  .a + .a {
    border-top: 1px solid var(--field);
  }
</style>
