<script lang="ts">
  // The clocks for people without a desk: which hang where, and one press to
  // put up another.
  import Icon from "@cell/ui/Icon.svelte";
  import { ago, at, data, Doing, go, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Clock } from "../api.ts";
  import ClockSheet from "./ClockSheet.svelte";
  import CodeSheet from "./CodeSheet.svelte";
  const all = data(() => api.listClocks({}), ["clocks", "people"]);
  const clocks = $derived(all.value?.clocks ?? []), teams = $derived(all.value?.teams ?? []);
  let another = $state(false), team = $state<string>(), name = $state("");
  const whose = $derived(team ?? teams.find(Boolean) ?? "");
  // What the agent, a card or a link leads to.
  const picked = $derived(clocks.find((c) => c.id === at.query.get("clock")));
  const code = $derived(at.query.get("code") ?? undefined);
  const pick = (c?: Clock) => go(c ? `/settings?clock=${c.id}` : "/settings", true);
  const doing = new Doing();
  let fresh = $state("");
  const open = () =>
    doing.do(async () => {
      const c = await api.openClock({ team: whose || undefined, name: name.trim() || (whose ? undefined : t("Alle", "Everyone")) });
      [another, team, name, fresh] = [false, undefined, "", c.id];
      await all.again();
      pick(c);
    }, true);
  const used = (c: Clock) => (c.used ? t(`zuletzt benutzt ${ago(c.used)}`, `last used ${ago(c.used)}`) : t("wartet noch auf ein Gerät", "still waits for a device"));
</script>

{#if clocks.length || teams.length}
  <section class="card" id="clocks">
    <h2 class="ct"><Icon name="clock" />{t("Uhr für alle ohne Schreibtisch", "A clock for everyone without a desk")}{#if clocks.length && !another}<button class="lk end" onclick={() => (another = true)}>{t("Noch eine", "Another")}</button>{/if}</h2>
    {#if clocks.length}
      <div class="rows">{#each clocks as c (c.id)}
        <button class="row" onclick={() => pick(c)}><span class="mid"><b class="cut">{c.name}</b><small>{c.people.length === 1 ? t("Ein Mensch", "One person") : t(`${c.people.length} Menschen`, `${c.people.length} people`)}, {used(c)}</small></span><Icon name="arrow" size={13} /></button>
      {/each}</div>
    {:else}<p class="says small">{t("Ein Tablet oder ein altes Handy wird zur Uhr. Wer kommt, tippt auf den eigenen Namen und die PIN. Niemand braucht dafür eine Mailadresse oder ein Passwort.", "A tablet or an old phone becomes the clock. Whoever comes in taps their name and their PIN. Nobody needs a mail address or a password for it.")}</p>{/if}
    {#if another || !clocks.length}
      <form class="new" onsubmit={(e) => (e.preventDefault(), open())}>
        {#if teams.length > 1}<label class="field"><span>{t("Wer benutzt sie?", "Who uses it?")}</span><select value={whose} onchange={(e) => (team = e.currentTarget.value)}>{#each teams as x (x)}<option value={x}>{x || t("Alle zusammen", "Everyone together")}</option>{/each}</select></label>{/if}
        <label class="field"><span>{t("Wo hängt sie?", "Where does it hang?")}</span><input bind:value={name} placeholder={whose || t("Zum Beispiel Eingang", "For example Entrance")} /></label>
        <button class="b p l" disabled={doing.now}>{t("Uhr aufhängen", "Put up the clock")}</button>
      </form>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{:else if all.fault}<Fault fault={all.fault} again={all.again} small />{/if}
  </section>
{/if}
{#if code}<CodeSheet person={code} onclose={() => (pick(picked), all.again())} />
{:else if picked}{#key picked.id}<ClockSheet clock={picked} now={fresh === picked.id} onclose={() => pick()} ondone={all.again} />{/key}{/if}

<style>
  .row {
    text-align: left;
  }
  .mid {
    display: grid;
  }
  .row > :global(svg) {
    color: var(--mute);
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
  }
  .new {
    display: grid;
    gap: 14px;
    margin-top: 16px;
  }
  .new .b {
    justify-self: start;
  }
  .ct button {
    border: 0;
    background: none;
    padding: 0;
  }
</style>
