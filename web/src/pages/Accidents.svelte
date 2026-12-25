<script lang="ts">
  // The first-aid book: every accident of the last five years, small ones too.
  // For who looks after people; health data, so it stands in no menu.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, t, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Lost from "../parts/Lost.svelte";
  import { api, type Accident } from "../api.ts";
  import { tables } from "../parts/accident/accident.ts";
  import AccidentSheet from "../parts/accident/AccidentSheet.svelte";
  import { between, iso, longDay } from "../words.ts";
  let { me }: { me: Me } = $props();
  const all = data(() => api.listAccidents({ all: true }), tables);
  const l = $derived(all.value?.accidents);
  const years = $derived([...new Set(l?.map((a) => a.day.slice(0, 4)))]);
  const today = iso(new Date());
  let write = $state(false);
  const stand = (a: Accident) => (a.outside ? t("von außerhalb", "from outside") : a.reported ? t("gemeldet", "reported") : a.due ? (between(today, a.due) < 0 ? t("jetzt melden", "report it now") : t(`melden bis ${longDay(a.due)}`, `report by ${longDay(a.due)}`)) : "");
</script>

<div class="page">
  <header class="head headrow">
    <div>
      <p class="eyebrow"><a class="lk" href="/proofs">{t("Nachweise", "Proofs")}</a></p>
      <h1 class="headline">{t("Unfälle bei der Arbeit", "Accidents at work")}</h1>
      <p class="lead">{t("Auch der kleine Schnitt gehört hierher. Jeder Eintrag bleibt fünf Jahre und geht dann von selbst.", "The small cut belongs here too. Each entry stays for five years and then goes by itself.")}</p>
    </div>
    <div class="acts"><button class="b l" onclick={() => (write = true)}><Icon name="plus" size={14} />{t("Aufschreiben", "Write one down")}</button></div>
  </header>
  {#if all.fault}<Lost fault={all.fault} again={all.again} to="/me" all={t("Zu meiner Akte", "To my file")} />
  {:else if !l}<div class="wait tall"></div>
  {:else if !l.length}
    <section class="card"><Empty mood="happy" title={t("Noch nichts passiert", "Nothing has happened yet")} text={t("Verletzt sich jemand, reicht ein Satz. Ich sage dann, ob etwas zu melden ist.", "If somebody gets hurt, one sentence is enough. I say whether anything has to be reported.")} /></section>
  {:else}
    {#each years as y (y)}
      <section class="card">
        <h2 class="ct">{y}</h2>
        <div class="rows">
          {#each l.filter((a) => a.day.startsWith(y)) as a (a.id)}
            <a class="row" href="/accidents/{a.id}"><Avatar name={a.name} size={32} /><span class="mid"><b class="cut">{a.name}, {longDay(a.day)}</b><small class="cut">{a.what}</small></span>{#if stand(a)}<span class="tag">{stand(a)}</span>{/if}</a>
          {/each}
        </div>
      </section>
    {/each}
  {/if}
</div>
{#if write}<AccidentSheet {me} onclose={() => (write = false)} ondone={all.again} />{/if}

<style>
  .tall {
    height: 320px;
  }
  .mid {
    display: grid;
  }
  @media (max-width: 32.5em) {
    .row {
      flex-wrap: wrap;
    }
    .mid {
      flex-basis: calc(100% - 2.75rem);
    }
    .tag {
      margin-left: 44px;
    }
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
  }
</style>
