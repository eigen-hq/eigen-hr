<script lang="ts">
  // Who is here, as a picture: five weeks, a line per person, and time off
  // as light on it. Why someone is away shows only to who has to know.
  import { holds } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, daysTo, first, list, t, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Away, type Mate } from "../api.ts";
  import Closings from "../parts/Closings.svelte";
  import HomeSheet from "../parts/HomeSheet.svelte";
  import LeaveSheet from "../parts/LeaveSheet.svelte";
  import NextWeekCard from "../parts/NextWeek.svelte";
  import SickSheet from "../parts/SickSheet.svelte";
  import { NextWeek } from "../nextweek.svelte.ts";
  import { add, between, holiday, iso, kind, longDay, monday, monthName, span, weekday, weekLetters } from "../words.ts";
  let { me }: { me: Me } = $props();
  const LEN = 35;
  const today = iso(new Date());
  const from = $derived(at.query.get("from") || monday(today));
  const to = $derived(add(from, LEN - 1));
  const off = data(() => api.listAway({ from, to }), ["absences", "freedays", "homes"]);
  const now = data(() => api.listAway({ from: today, to: today }), ["absences", "homes"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const days = $derived(Array.from({ length: LEN }, (_, i) => add(from, i)));
  const free = $derived(new Map(off.value?.holidays.map((h) => [h.day, holiday(h.name)])));
  const here = $derived((staff.value?.people ?? []).filter((p) => p.stage === "here" || (p.stage === "coming" && p.start! <= to)));
  const own = $derived(here.find((p) => p.id === me.more.id)?.team ?? "");
  const teams = $derived([...Map.groupBy(here, (p) => p.team || t("Ohne Team", "No team"))].sort(([a], [b]) => (a === own ? -1 : b === own ? 1 : a.localeCompare(b))));
  const of = $derived(Map.groupBy(off.value?.away ?? [], (a) => a.person));
  const away = $derived(new Set((now.value?.away ?? []).filter((a) => a.state === "yes").map((a) => a.person)));
  const n = $derived(here.filter((p) => p.stage === "here" && away.has(p.id)).length);
  // Who works from home is at work: a small house on the day, and a word on today.
  const homes = $derived(new Set((off.value?.home ?? []).flatMap((h) => h.days.map((d) => h.person + d))));
  const home = $derived(here.filter((p) => now.value?.home?.some((h) => h.person === p.id)));
  const says = $derived(home.length === 1 ? (home[0]!.id === me.more.id ? t("Du arbeitest zu Hause.", "You work from home.") : t(`${home[0]!.name} arbeitet zu Hause.`, `${home[0]!.name} works from home.`)) : t(`Zu Hause arbeiten ${list(home.map((p) => (p.id === me.more.id ? "du" : first(p.name))))}.`, `${list(home.map((p) => (p.id === me.more.id ? "you" : first(p.name))))} work from home.`));
  // On a public holiday "everyone is here" would be wrong, and on a Sunday too.
  const feast = $derived(now.value?.holidays[0]?.name);
  const all = $derived(here.filter((p) => p.stage === "here").length);
  const title = $derived.by(() => {
    if (feast) return t(`Heute ist ${holiday(feast)}.`, `Today is ${holiday(feast)}.`);
    if (n > 1) return t(`Heute sind ${n} von ${all} nicht da.`, `${n} of ${all} are away today.`);
    if (n) return t(`Heute fehlt nur ${here.find((p) => away.has(p.id))?.name}.`, `Only ${here.find((p) => away.has(p.id))?.name} is away today.`);
    if (weekday(today) % 6 === 0) return t("Heute ist niemand krank oder im Urlaub.", "Nobody is ill or on leave today.");
    return home.length ? t("Heute arbeiten alle.", "Everyone is at work today.") : t("Heute sind alle da.", "Everyone is here today.");
  });
  // Who looks on a day off wants to know how it goes on.
  const next = new NextWeek(), rest = $derived(!!feast || weekday(today) % 6 === 0);
  const ahead = $derived(from === monday(today) ? next.says : "");
  const lead = $derived([ahead && (rest ? title : ahead), feast && n ? t(`${n} von ${all} sind auch sonst nicht da.`, `${n} of ${all} are away anyway.`) : "", home.length ? says : ""].filter(Boolean).join(" "));
  const used = $derived(here.some((p) => p.team === own && off.value?.home?.some((h) => h.person === p.id)));
  let homeSheet = $state(false);
  const months = $derived([...Map.groupBy(days, (d) => d.slice(0, 7))].map(([m, ds]) => ({ m, n: ds.length })));
  const place = (a: Away) => {
    const s = Math.max(0, between(from, a.first)), e = Math.min(LEN - 1, between(from, a.last));
    return `${s + 2} / ${e + 3}`;
  };
  let forWhom = $state<{ p: Mate; what: "leave" | "sick" }>();
  let picked = $state<Mate>();
</script>

<div class="page">
  <header class="head headrow">
    <div {@attach holds("team/head", !!now.value && !!staff.value)}>
      <p class="eyebrow">{t("Wer ist da", "Who is here")}</p>
      <h1 class="headline">{now.value && staff.value ? (rest && ahead) || title : " "}</h1>
      {#if staff.value && lead}<p class="lead">{lead}</p>{/if}
    </div>
    <nav class="acts" aria-label={t("Zeitraum", "Period")}>
      <a class="b round" href="/team?from={add(from, -28)}" aria-label={t("Früher", "Earlier")}><Icon name="back" size={14} /></a>
      {#if from !== monday(today)}<a class="b" href="/team">{t("Heute", "Today")}</a>{/if}
      <a class="b round" href="/team?from={add(from, 28)}" aria-label={t("Später", "Later")}><Icon name="arrow" size={14} /></a>
    </nav>
  </header>

  {#if off.fault}<Fault fault={off.fault} again={off.again} />
  {:else if !off.value || !staff.value}<div class="wait tall"></div>
  {:else}
    {#if from === monday(today)}<NextWeekCard {next} />{/if}
    <section class="card cal">
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="scroll" role="region" tabindex="0" aria-label={t("Wer wann nicht da ist", "Who is away when")}>
        <div class="g top" style:--n={LEN}>
          <span></span>
          {#each months as { m, n: w } (m)}<b class="m" style:grid-column="span {w}">{w > 3 ? monthName(m + "-01", w > 8 ? "long" : "short") : ""}</b>{/each}
        </div>
        <div class="g top" style:--n={LEN}>
          <span></span>
          {#each days as d, i (d)}<span class="d" class:rest={weekday(d) === 0 || weekday(d) === 6 || free.has(d)} class:now={d === today} title={free.get(d)}><small>{weekLetters[i % 7]}</small>{+d.slice(8)}</span>{/each}
        </div>
        {#each teams as [team, ps] (team)}
          <h2>{team}</h2>
          {#each ps as p (p.id)}
            <div class="g line" style:--n={LEN}>
              <button class="name" onclick={() => (picked = p)} disabled={!p.mine}><Avatar name={p.name} size={24} /><span class="cut">{p.id === me.more.id ? t("Du", "You") : p.name}</span></button>
              {#each days as d, i (d)}<i class="c" class:rest={weekday(d) === 0 || weekday(d) === 6 || free.has(d)} class:now={d === today} style:grid-column={i + 2}>{#if homes.has(p.id + d)}<span role="img" aria-label={t(`Zu Hause am ${longDay(d)}`, `At home on ${longDay(d)}`)} title={t("Arbeitet zu Hause", "Works from home")}><Icon name="home" size={13} /></span>{/if}</i>{/each}
              {#if p.stage === "coming"}<span class="bar first" style:grid-column="{between(from, p.start!) + 2} / span 4">{t("fängt an", "starts")}</span>{/if}
              {#each of.get(p.id) ?? [] as a, i (a.id ?? i)}
                {#if a.last >= from && a.first <= to}
                  {@const says = `${a.kind ? kind(a.kind) : t("Nicht da", "Away")}${a.part === "morning" ? t(" am Vormittag", " in the morning") : a.part === "afternoon" ? t(" am Nachmittag", " in the afternoon") : ""}, ${a.open ? t(`seit ${longDay(a.first)}`, `since ${longDay(a.first)}`) : span(a.first, a.last)}${a.state === "asked" ? t(", noch nicht entschieden", ", not decided yet") : ""}`}
                  <span class="bar {a.kind ?? ''}" class:asked={a.state === "asked"} class:open={a.open} class:am={a.part === "morning"} class:pm={a.part === "afternoon"} style:grid-column={place(a)} title={says}><span class="vh">{says}</span></span>
                {/if}
              {/each}
            </div>
          {/each}
        {/each}
      </div>
      <p class="key">
        <span><i class="bar"></i>{me.more.hr || me.more.lead ? t("Urlaub und anderes", "Leave and other") : t("Nicht da", "Away")}</span>
        {#if me.more.hr || me.more.lead}<span><i class="bar sick"></i>{t("Krank", "Sick")}</span>{/if}
        <span><i class="bar asked"></i>{t("Angefragt", "Asked for")}</span>
        {#if homes.size}<span><Icon name="home" size={13} />{t("Arbeitet zu Hause", "Works from home")}{#if used}<button class="lk" onclick={() => (homeSheet = true)}>{t("Deine Tage", "Your days")}</button>{/if}</span>{/if}
        {#each off.value.holidays as h (h.day)}<span class="mute">{longDay(h.day)}: {holiday(h.name)}</span>{/each}
      </p>
    </section>
    <Closings hr={!!me.more.hr} teams={[...new Set(here.map((p) => p.team).filter(Boolean))].sort() as string[]} ondone={off.again} />
  {/if}
</div>

{#if homeSheet}<HomeSheet onclose={() => (homeSheet = false)} ondone={() => (off.again(), now.again())} />{/if}
{#if picked}
  {@const p = picked}
  <Sheet title={p.name} onclose={() => (picked = undefined)}>
      <div class="stack">
        <p class="says">{[p.title, p.team].filter(Boolean).join(", ")}{#if p.away}. {daysTo(p.away) === 0 ? t("Heute nicht da.", "Not here today.") : t(`Nicht da bis ${longDay(p.away)}.`, `Away until ${longDay(p.away)}.`)}{/if}</p>
        <div class="acts">
          <button class="b l" onclick={() => ((forWhom = { p, what: "leave" }), (picked = undefined))}>{t("Freie Tage eintragen", "Enter time off")}</button>
          <button class="b l" onclick={() => ((forWhom = { p, what: "sick" }), (picked = undefined))}>{t("Krank melden", "Report ill")}</button>
          <a class="b q l" href="/people/{p.id}">{t("Akte öffnen", "Open the file")}</a>
        </div>
      </div>
  </Sheet>
{/if}
{#if forWhom?.what === "leave"}<LeaveSheet person={forWhom.p.id} me={forWhom.p.id} name={forWhom.p.name} onclose={() => (forWhom = undefined)} ondone={off.again} />
{:else if forWhom}<SickSheet person={forWhom.p.id} name={forWhom.p.name} hr={!!me.more.hr} onclose={() => (forWhom = undefined)} ondone={off.again} />{/if}

<style>
  .tall {
    height: 520px;
  }
  .cal {
    padding-right: 0;
  }
  .scroll {
    --under: var(--surface);
    /* The names stay in place while the days pass under them, so they need the card's own color, solid. */
    overflow-x: auto;
    padding-right: var(--s5);
  }
  :global(:root[data-lv]) .scroll {
    --under: linear-gradient(var(--shade), var(--shade)), var(--bg-page);
  }
  .g {
    display: grid;
    grid-template-columns: 10.75rem repeat(var(--n), minmax(22px, 1fr));
    align-items: center;
    min-width: max-content;
  }
  .m {
    padding-left: 6px;
    font-size: var(--t-sm);
  }
  .top > span:first-child,
  .name {
    position: sticky;
    left: 0;
    z-index: 2;
  }
  .d {
    display: grid;
    justify-items: center;
    padding: 4px 0 8px;
    font-size: var(--t-cap);
    font-variant-numeric: tabular-nums;
  }
  .d small {
    color: var(--mute);
    font-size: var(--t-mark);
  }
  .d.rest {
    color: var(--mute);
  }
  .d.now {
    font-weight: 700;
    text-decoration: underline;
    text-decoration-thickness: 2px;
    text-underline-offset: 4px;
  }
  h2 {
    position: sticky;
    left: 0;
    width: fit-content;
    margin: 12px 0 4px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .line {
    height: 34px;
  }
  .line > * {
    grid-row: 1;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 9px;
    height: 32px;
    padding: 0 10px 0 0;
    border: 0;
    background: var(--under);
    font-size: var(--t-sm);
    text-align: left;
    opacity: 1;
  }
  .name:not(:disabled):hover span {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .c {
    align-self: stretch;
    border-left: 1px solid color-mix(in oklch, var(--ink) 5%, transparent);
  }
  .c span {
    display: grid;
    place-items: center;
    height: 100%;
  }
  .c.rest {
    background: color-mix(in oklch, var(--ink) 4%, transparent);
  }
  .c.now {
    background: color-mix(in oklch, var(--ink) 9%, transparent);
  }
  .bar {
    z-index: 1;
    height: 16px;
    margin: 0 2px;
    border-radius: 99px;
    background: var(--light);
    box-shadow: 0 0 16px -4px color-mix(in oklch, var(--g1) 60%, transparent);
    animation: growx 0.6s var(--ease) both;
    transform-origin: left;
  }
  .sick {
    background: color-mix(in oklch, var(--ink) 42%, transparent);
    box-shadow: none;
  }
  .asked {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .am,
  .pm {
    width: calc(50% - 2px);
  }
  .pm {
    justify-self: end;
  }
  .bar.open {
    border-radius: 99px 0 0 99px;
    mask: linear-gradient(90deg, #000 40%, transparent);
  }
  .first {
    height: auto;
    background: none;
    box-shadow: none;
    font-size: var(--t-cap);
    font-weight: 600;
    white-space: nowrap;
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin-top: 18px;
    color: var(--t2);
    font-size: var(--t-cap);
  }
  .key span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .key .bar {
    display: block;
    width: 22px;
    height: 10px;
    margin: 0;
    animation: none;
  }
  @media (max-width: 45em) {
    .g {
      grid-template-columns: 7rem repeat(var(--n), 24px);
    }
  }
</style>
