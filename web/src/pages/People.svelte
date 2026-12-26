<script lang="ts">
  // Everyone who works here: by team, or as the picture of who leads whom.
  import { holds } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, daysTo, go, t, tell, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Mate } from "../api.ts";
  import HireSheet from "../parts/HireSheet.svelte";
  import LeftSheet from "../parts/LeftSheet.svelte";
  import ListSheet from "../parts/ListSheet.svelte";
  import { longDay } from "../words.ts";
  let { me }: { me: Me } = $props();
  const staff = data(() => api.listStaff({}), ["people", "absences", "terms"]);
  const all = $derived(staff.value?.people ?? []);
  const here = $derived(all.filter((p) => p.stage === "here"));
  const coming = $derived(all.filter((p) => p.stage === "coming"));
  const bare = $derived(all.filter((p) => p.stage === "new"));
  const aside = $derived(all.filter((p) => p.stage === "aside"));
  const gone = $derived(all.filter((p) => p.stage === "left"));
  const teams = $derived([...Map.groupBy(here, (p) => p.team || t("Ohne Team", "No team"))].sort(([, a], [, b]) => b.length - a.length));
  const named = $derived(new Set(here.map((p) => p.team).filter(Boolean)).size);
  const view = $derived(at.query.get("view") === "tree" ? "tree" : "teams");
  const ids = $derived(new Set(here.map((p) => p.id)));
  const under = (id: string) => here.filter((p) => (ids.has(p.lead) && p.lead !== p.id ? p.lead : "") === id);
  let hiring = $state(at.query.get("hire") === "1"), whom = $state<Mate>();
  /** One after the other, as the start page asks for it: everyone with an account and no file. */
  const row = $derived(at.query.has("new"));
  let done = $state<string[]>([]), said = $state("");
  const left = $derived(row ? bare.filter((p) => !done.includes(p.id)) : []);
  const turn = $derived(whom ?? left[0]);
  const shut = () => ((hiring = false), (whom = undefined), (done = []), (said = ""), (row || at.query.has("hire")) && go("/people", true));
  /** The next one stands where a word about the last one would pop up, so that word goes into the sheet. */
  const next = (id: string, words: string) => (left.some((p) => p.id !== id) ? ((done = [...done, id]), (said = words)) : (tell(words, { undo: true }), shut()));
  const listing = $derived(at.query.has("list")), balances = $derived(at.query.has("left"));
  // Who opens somebody's file or not, a colleague has an address too: a search and a link lead here.
  const to = (who?: string) => go(["/people", new URLSearchParams({ ...(view === "tree" ? { view } : {}), ...(who ? { who } : {}) })].join("?").replace(/\?$/, ""), true);
  const picked = $derived(all.find((p) => p.id === at.query.get("who")));
  const open = (p: Mate) => (p.mine ? go("/people/" + p.id) : to(p.id));
  const words = [t("Niemand", "Nobody"), t("Ein Mensch", "One person"), t("Zwei Menschen", "Two people")];
</script>

{#snippet card(p: Mate, sub: string)}
  <button class="row" onclick={() => open(p)}>
    <Avatar name={p.name} size={36} />
    <span class="mid"><b class="cut">{p.name}</b><small class="cut">{sub}</small></span>
    {#if p.away}<span class="tag">{daysTo(p.away) === 0 ? t("heute weg", "away today") : t(`bis ${longDay(p.away)}`, `until ${longDay(p.away)}`)}</span>{/if}
  </button>
{/snippet}

{#snippet tree(id: string)}
  <ul>
    {#each under(id) as p (p.id)}
      <li>
        <button class="node" onclick={() => open(p)}><Avatar name={p.name} size={34} /><span><b>{p.name}</b><small>{p.title || p.team}</small></span></button>
        {#if under(p.id).length}{@render tree(p.id)}{/if}
      </li>
    {/each}
  </ul>
{/snippet}

<div class="page">
  <header class="head headrow">
    <div {@attach holds("people/head", !!staff.value)}>
      <p class="eyebrow">{t("Menschen", "People")}</p>
      <h1 class="headline">{!staff.value ? " " : !here.length ? t("Wer arbeitet hier?", "Who works here?") : `${words[here.length] ?? t(`${here.length} Menschen`, `${here.length} people`)}${!named ? "" : named === 1 ? t(", ein Team", ", one team") : t(`, ${named} Teams`, `, ${named} teams`)}.`}</h1>
      {#if coming.length}<p class="lead">{coming.length === 1 ? t(`${coming[0]!.name} fängt am ${longDay(coming[0]!.start!)} an.`, `${coming[0]!.name} starts on ${longDay(coming[0]!.start!)}.`) : t(`${coming.length} fangen bald an.`, `${coming.length} start soon.`)}</p>{/if}
    </div>
    <div class="acts">
      {#if here.length}<div class="seg" role="radiogroup" aria-label={t("Ansicht", "View")}>
        <button role="radio" aria-checked={view === "teams"} onclick={() => go("/people", true)}>{t("Teams", "Teams")}</button>
        <button role="radio" aria-checked={view === "tree"} onclick={() => go("/people?view=tree", true)}>{t("Wer führt wen", "Who leads whom")}</button>
      </div>{/if}
      {#if me.more.hr}
        <button class="b l" class:p={staff.value && !here.length} onclick={() => go("/people?list=1", true)}><Icon name="files" size={14} />{t("Liste hochladen", "Upload a list")}</button>
        <button class="b l" class:p={here.length} onclick={() => ((whom = undefined), (hiring = true))}><Icon name="plus" size={14} />{t("Jemanden einstellen", "Hire someone")}</button>
      {:else if me.more.lead}
        <button class="b l" onclick={() => (hiring = true)}><Icon name="plus" size={14} />{t("Jemanden einstellen", "Hire someone")}</button>
      {/if}
    </div>
  </header>

  {#if staff.fault}<Fault fault={staff.fault} again={staff.again} />
  {:else if !staff.value}<div class="grid2">{#each { length: 4 } as _, i (i)}<div class="wait tall"></div>{/each}</div>
  {:else if !all.length}
    <section class="card"><Empty mood="hello" title={t("Hier stehen bald alle, die mitarbeiten", "Everyone who works here will stand here")} text={t("Wer ein Konto auf der Plattform hat, kommt von selbst dazu.", "Whoever has an account on the platform joins by themselves.")} /></section>
  {:else}
    {#if (coming.length || bare.length) && (me.more.hr || me.more.lead)}
      <div class="grid2">
        {#if coming.length}<section class="card"><h2 class="ct"><Icon name="calendar" />{t("Fangen bald an", "Starting soon")}</h2><div class="rows">{#each coming as p (p.id)}{@render card(p, t(`${p.title}, ab ${longDay(p.start!)}`, `${p.title}, from ${longDay(p.start!)}`))}{/each}</div></section>{/if}
        {#if bare.length}<section class="card need"><h2 class="ct"><Icon name="info" />{t("Haben ein Konto, aber noch keine Akte", "Have an account but no file yet")}</h2><div class="rows">{#each bare as p (p.id)}<button class="row" onclick={() => ((whom = p), (hiring = true))}><Avatar name={p.name} size={36} /><span class="mid"><b>{p.name}</b><small>{t("Ersten Tag und Stunden eintragen", "Enter first day and hours")}</small></span><Icon name="arrow" size={13} /></button>{/each}</div></section>{/if}
      </div>
    {/if}
    {#if view === "tree"}
      <section class="card tree">{@render tree("")}</section>
    {:else}
      <div class="grid2">
        {#each teams as [team, ps] (team)}
          <section class="card"><h2 class="ct"><Icon name="team" />{team}<span class="end">{ps.length}</span></h2><div class="rows">{#each ps as p (p.id)}{@render card(p, p.title)}{/each}</div></section>
        {/each}
      </div>
    {/if}
    {#if aside.length}
      <details class="card gone"><summary>{aside.length === 1 ? t("Ein Konto gehört zu niemandem, der hier arbeitet", "One account belongs to nobody who works here") : t(`${aside.length} Konten gehören zu niemandem, der hier arbeitet`, `${aside.length} accounts belong to nobody who works here`)}</summary><div class="rows">{#each aside as p (p.id)}<button class="row" onclick={() => ((whom = p), (hiring = true))}><Avatar name={p.name} size={36} /><span class="mid"><b class="cut">{p.name}</b><small class="cut">{t("Arbeitet doch hier? Dann hier eintragen.", "Works here after all? Enter it here.")}</small></span></button>{/each}</div></details>
    {/if}
    {#if gone.length}
      <details class="card gone"><summary>{gone.length === 1 ? t("Eine Person war früher hier", "One person was here before") : t(`${gone.length} waren früher hier`, `${gone.length} were here before`)}</summary><div class="rows">{#each gone as p (p.id)}{@render card(p, p.title)}{/each}</div></details>
    {/if}
  {/if}
</div>

{#if picked}
  {@const p = picked}
  <Sheet title={p.name} onclose={() => to()}>
    <div class="stack">
      <div class="who"><Avatar name={p.name} size={64} /><div><p class="t-title">{p.title}</p><p class="t2">{p.team}</p></div></div>
      {#if p.away}<p class="says">{daysTo(p.away) === 0 ? t("Heute nicht da.", "Not here today.") : t(`Nicht da bis ${longDay(p.away)}.`, `Away until ${longDay(p.away)}.`)}</p>{/if}
      {#if p.lead}<p class="says">{t("Leitung", "Lead")}: {all.find((x) => x.id === p.lead)?.name ?? ""}</p>{/if}
      {#if p.mail}<div class="acts"><a class="b l" href="mailto:{p.mail}"><Icon name="mail" size={14} />{p.mail}</a></div>{/if}
    </div>
  </Sheet>
{/if}
{#if me.more.hr && (hiring || (row && staff.value))}{#key turn?.id}<HireSheet whom={turn} people={here} more={left.length - 1} {said} onnext={left.length ? next : undefined} onclose={shut} />{/key}
{:else if me.more.lead && hiring}<HireSheet wish people={here} onclose={shut} />{/if}

{#if listing && me.more.hr}<ListSheet {me} onclose={() => go("/people", true)} />{/if}
{#if balances && me.more.hr}<LeftSheet onclose={() => go("/people", true)} />{/if}

<style>
  .tall {
    height: 220px;
  }
  .row .mid {
    display: grid;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .gone .rows {
    margin-top: 12px;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .tree {
    overflow-x: auto;
  }
  .tree :global(ul ul) {
    position: relative;
    margin-left: 27px;
    padding-left: 26px;
  }
  .tree :global(ul ul > li) {
    position: relative;
  }
  .tree :global(ul ul > li::before) {
    content: "";
    position: absolute;
    left: -26px;
    top: -8px;
    width: 20px;
    height: 34px;
    border: solid color-mix(in oklch, var(--ink) 22%, transparent);
    border-width: 0 0 1.5px 1.5px;
    border-radius: 0 0 0 12px;
  }
  .tree :global(ul ul > li:not(:last-child)::after) {
    content: "";
    position: absolute;
    left: -26px;
    top: 0;
    bottom: 0;
    width: 1.5px;
    background: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  .node {
    display: inline-flex;
    align-items: center;
    gap: 12px;
    margin: 3px 0;
    padding: 6px 16px 6px 8px;
    border: 0;
    border-radius: 99px;
    background: none;
    text-align: left;
  }
  .node:hover {
    background: var(--tint-ink);
  }
  .node span {
    display: grid;
  }
</style>
