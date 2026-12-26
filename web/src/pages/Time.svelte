<script lang="ts">
  // A week of work: every day as light on one axis, what is only a guess as
  // an outline, one yes for all of it, and where the time went.
  import { holds, roomOf } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, Doing, first, go, list, t, tell, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Day, type Project } from "../api.ts";
  import Calendar from "../parts/Calendar.svelte";
  import DayBar, { axis } from "../parts/DayBar.svelte";
  import DaySheet from "../parts/DaySheet.svelte";
  import HoursSheet from "../parts/HoursSheet.svelte";
  import HoursTable from "../parts/HoursTable.svelte";
  import ProjectSheet from "../parts/ProjectSheet.svelte";
  import TeamHours from "../parts/TeamHours.svelte";
  import { account, add, clock, dayName, holiday, hours, iso, kind, longDay, monday } from "../words.ts";
  let { me }: { me: Me } = $props();
  const person = $derived(at.query.get("person") ?? undefined);
  const today = iso(new Date());
  const from = $derived(at.query.get("week") || monday(at.query.get("day") || today));
  const sheet = data(() => api.getDays({ person, from, to: add(from, 6) }), ["days", "bookings", "absences", "projects", "terms"]);
  const open = data(() => api.getDays({ person, from: add(today, -60), to: add(today, -1) }), ["days", "absences"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const v = $derived(sheet.value);
  const who = $derived(staff.value?.people.find((p) => p.id === (person ?? me.more.id)));
  const others = $derived(staff.value?.people.filter((p) => p.mine && p.stage === "here") ?? []);
  const mine = $derived(!person || person === me.more.id);
  const link = (week: string, p = person) => "/time?" + new URLSearchParams({ ...(p && p !== me.more.id ? { person: p } : {}), ...(week !== monday(today) ? { week } : {}) });
  // A day of the clock nobody ended stands with the end it most likely had.
  const workOf = (d: Day) => d.proposed?.work ?? d.work;
  const range = $derived(axis((v?.days ?? []).flatMap(workOf)));
  const left = $derived((v?.days ?? []).filter((d) => d.state === "open" && d.day < today));
  const old = $derived((open.value?.days ?? []).filter((d) => d.state === "open" && d.day < from));
  let project = $state<Project | "new">();
  let tapped = $state.raw<Day>(), table = $state(false);
  // A card can lead right into a day, or to how the account came about.
  const picked = $derived(tapped ?? v?.days.find((d) => d.day === at.query.get("day")));
  const story = $derived(link(from) + (link(from).includes("?") ? "&" : "?") + "account=1");
  const agree = (l: Day[]) => doing.do(async () => ((await api.agreeDays({ days: l.map((d) => d.day) })) && tell(l.length > 1 ? t("Gut, die Tage bleiben so.", "Good, the days stay like that.") : t("Gut, der Tag bleibt so.", "Good, the day stays like that."), { undo: true }), sheet.again()));
  const looks = $derived(mine ? (v?.days ?? []).filter((d) => d.look) : []);
  const doing = new Doing();
  const confirm = (a: string, b: string) =>
    doing.do(async () => {
      await api.confirmDays({ person, from: a, to: b });
      tell(t("Danke, die Tage zählen.", "Thank you, the days count."), { undo: true });
      sheet.again();
      open.again();
    });
  const all = data(() => api.listProjects({}), ["projects"]);
  const spent = $derived.by(() => {
    const by = new Map<string, number>();
    for (const d of v?.days ?? []) for (const l of d.lines) by.set(l.project, (by.get(l.project) ?? 0) + l.minutes);
    return [...by].map(([id, min]) => ({ id, min, p: all.value?.projects.find((x) => x.id === id) })).sort((a, b) => b.min - a.min);
  });
  const now = $derived(new Date().getHours() * 60 + new Date().getMinutes());
  const label = $derived(from === monday(today) ? t("diese Woche", "this week") : from === add(monday(today), -7) ? t("letzte Woche", "last week") : t(`in der Woche ab ${longDay(from)}`, `in the week of ${longDay(from)}`));
</script>

<div class="page">
  <header class="head headrow">
    <div {@attach holds("time/head", !!v)}>
      <p class="eyebrow">{mine ? t("Deine Arbeitszeit", "Your working time") : t(`Arbeitszeit von ${who?.name ?? ""}`, `Working time of ${who?.name ?? ""}`)}</p>
      <h1 class="headline">{v ? `${hours(v.worked)} ${label}.` : " "}</h1>
      {#if v}<p class="lead bals"><a class="bal" href={story}>{t("Zeitkonto", "Time account")}<b>{account(v.balance)}</b><Icon name="arrow" size={13} /></a><span>{v.balance === 0 ? t("Über alle Wochen ist es ausgeglichen.", "Over all weeks it is even.") : v.balance > 0 ? t("Über alle Wochen ist das mehr als vereinbart.", "Over all weeks that is more than agreed.") : t("Über alle Wochen ist das weniger als vereinbart.", "Over all weeks that is less than agreed.")}</span></p>{/if}
    </div>
    <nav class="acts" aria-label={t("Woche", "Week")}>
      <a class="b round" href={link(add(from, -7))} aria-label={t("Woche davor", "Week before")}><Icon name="back" size={14} /></a>
      {#if from !== monday(today)}<a class="b" href={link(monday(today))}>{t("Diese Woche", "This week")}</a>{/if}
      <a class="b round" href={link(add(from, 7))} aria-label={t("Woche danach", "Week after")}><Icon name="arrow" size={14} /></a>
    </nav>
  </header>

  {#if others.length > 1 || (!staff.value && roomOf("time/who", 0))}
    <div class="who" {@attach holds("time/who", !!staff.value)} role="group" aria-label={t("Von wem?", "Whose?")}>
      {#each [...others].sort((a, b) => (a.id === me.more.id ? -1 : b.id === me.more.id ? 1 : 0)) as p (p.id)}
        <button class="chip" class:sel={p.id === (person ?? me.more.id)} aria-pressed={p.id === (person ?? me.more.id)} onclick={() => go(link(from, p.id))}><Avatar name={p.name} size={22} />{p.id === me.more.id ? t("Ich", "Me") : first(p.name)}</button>
      {/each}
    </div>
  {/if}

  {#if old.length}
    <section class="card need early">
      <div><p class="t-title">{old.length === 1 ? t("Von früher ist noch ein Tag offen", "One earlier day is still open") : t(`Von früher sind noch ${old.length} Tage offen`, `${old.length} earlier days are still open`)}</p><p class="says">{old.length === 1 ? t(`Es ist der ${longDay(old[0]!.day)}.`, `It is ${longDay(old[0]!.day)}.`) : t(`Der älteste ist der ${longDay(old[0]!.day)}.`, `The oldest is ${longDay(old[0]!.day)}.`)}</p></div>
      <div class="acts"><a class="b l" href={link(monday(old[0]!.day))}>{t("Ansehen", "Have a look")}</a></div>
    </section>
  {/if}

  {#if sheet.fault}<Fault fault={sheet.fault} again={sheet.again} />
  {:else if !v}<div class="wait tall"></div>
  {:else}
    <section class="card" class:need={left.length > 0}>
      {#if left.length}
        <div class="yes">
          <div><p class="t-title">{left.length === 1 ? t("Ein Tag braucht noch dein Ja", "One day still needs your yes") : t(`${left.length} Tage brauchen noch dein Ja`, `${left.length} days still need your yes`)}</p><p class="says">{left.length === 1 ? t("Ich habe ihn so ausgefüllt, wie der Tag sonst ist.", "I filled it in the way that day usually is.") : t("Ich habe sie so ausgefüllt, wie die Tage sonst sind.", "I filled them in the way the days usually are.")}</p></div>
          <button class="b p l" disabled={doing.now} onclick={() => confirm(left[0]!.day, left.at(-1)!.day)}><Icon name="check" size={14} />{left.length === 1 ? t("Den Tag bestätigen", "Confirm the day") : t(`Alle ${left.length} bestätigen`, `Confirm all ${left.length}`)}</button>
        </div>
      {/if}
      {#if looks.length > 1}
        {@const by = [...new Set(looks.map((d) => first(d.byName ?? "")))]}
        <div class="yes">
          <div><p class="t-title">{t(`${list(by)} ${by.length > 1 ? "haben" : "hat"} ${looks.length} Tage für dich eingetragen`, `${list(by)} entered ${looks.length} days for you`)}</p><p class="says">{t("Sie zählen schon so. Stimmt etwas nicht, tippe auf den Tag.", "They count like that already. If something is not right, tap the day.")}</p></div>
          <button class="b l" class:p={!left.length} disabled={doing.now} onclick={() => agree(looks)}><Icon name="check" size={14} />{t(`Alle ${looks.length} bestätigen`, `Confirm all ${looks.length}`)}</button>
        </div>
      {/if}
      {#if v.says}<p class="says small since">{v.says}</p>{/if}
      <ol class="week">
        {#each v.days as d (d.day)}
          {@const w = workOf(d)}
          {@const off = !w.length || (d.away && !d.halfAway && !d.work.length)}
          {@const bad = d.findings.filter((f) => f.code !== "sunday" && f.code !== "holiday")}
          <li class:today={d.day === today} class:dim={off || d.state === "ahead"}>
            <button class="day" onclick={() => (tapped = d)} title={`${dayName(d.day)}, ${longDay(d.day)}`}>
              <span class="n"><b>{dayName(d.day, "short")}</b> <small>{+d.day.slice(8)}.</small></span>
              <span class="pic">
                {#if off}<span class="off">{holiday(d.holiday) || (d.away ? kind(d.away) : d.day > today || d.state === "before" ? "" : t("frei", "off"))}</span>
                {:else}<DayBar work={w} idea={!!d.proposed} running={d.state === "running"} now={d.day === today ? now : undefined} {range} ticks={d.day === v.days.findLast((x) => workOf(x).length)?.day} />{/if}
              </span>
              <span class="h">
                {#if !off}<b class:t2={!!d.proposed}>{hours(!d.proposed ? d.minutes : w.reduce((a, s) => a + s.to - s.from, 0) - (d.proposed?.break ?? 0))}</b>{/if}
                <small>{d.state === "running" ? t("läuft", "running") : d.state === "open" ? (d.day < today ? t("Vorschlag", "a guess") : t("so wie sonst", "as usual")) : d.byName ? (d.by === me.more.id ? t("von dir eingetragen", "entered by you") : t(`von ${first(d.byName)}`, `by ${first(d.byName)}`)) : w.length && d.state === "done" ? `${clock(w[0]!.from)}–${clock(w.at(-1)!.to)}` : ""}</small>
              </span>
            </button>
            {#if d.lines.length}<p class="lines">{#each d.lines as l (l.id)}<span>{all.value?.projects.find((p) => p.id === l.project)?.name ?? ""} {hours(l.minutes)}{l.note ? `, ${l.note}` : ""}</span>{/each}</p>{/if}
            {#each (d.proposed?.lines ?? []).filter((l) => l.from) as l (l.project)}<p class="lines">{t(`${hours(l.minutes)} auf ${l.name}, wie an den meisten Tagen`, `${hours(l.minutes)} on ${l.name}, as on most days`)}</p>{/each}
            {#if d.look && mine}<div class="lines look"><Avatar name={d.byName ?? "?"} size={24} /><span>{d.was ? t(`${first(d.byName ?? "")} hat den Tag geändert. Du hattest ${hours(d.was.minutes)}.`, `${first(d.byName ?? "")} changed the day. You had ${hours(d.was.minutes)}.`) : w.length ? t(`${first(d.byName ?? "")} hat ${clock(w[0]!.from)} bis ${clock(w.at(-1)!.to)} Uhr eingetragen.`, `${first(d.byName ?? "")} entered ${clock(w[0]!.from)} to ${clock(w.at(-1)!.to)}.`) : t(`${first(d.byName ?? "")} hat eingetragen, dass du nicht gearbeitet hast.`, `${first(d.byName ?? "")} entered that you did not work.`)}</span>{#if looks.length < 2}<button class="b" disabled={doing.now} onclick={() => agree([d])}>{t("Passt so", "That is right")}</button>{/if}</div>{/if}
            {#each bad as f (f.code)}<p class="lines warn"><Icon name="info" size={14} /><span>{f.says}</span></p>{/each}
          </li>
        {/each}
      </ol>
      {#if mine || me.more.hr}<div class="cal"><button class="lk" onclick={() => (table = true)}><Icon name="files" size={14} />{t("Als Tabelle", "As a table")}</button>{#if mine}<Calendar />{/if}</div>{/if}
    </section>

    {#if mine && others.length > 1}<TeamHours {me} />{/if}
    <div class="grid2">
      <section class="card">
        <h2 class="ct"><Icon name="sliders" />{t(`Wofür ${label}`, `What for ${label}`)}<span class="end">{t(`${hours(spent.reduce((a, x) => a + x.min, 0))} auf Projekten`, `${hours(spent.reduce((a, x) => a + x.min, 0))} on projects`)}</span></h2>
        {#each spent as x, i (x.id)}
          <div class="p"><span class="cut">{x.p?.name ?? t("Projekt", "Project")}{#if x.p?.customer}<small>{x.p.customer}</small>{/if}</span><b>{hours(x.min)}</b><i><i style:width="{(x.min / spent[0]!.min) * 100}%" style:--i={i}></i></i></div>
        {:else}<p class="mute">{t("Diese Woche steht nichts auf einem Projekt. Öffne einen Tag, um Zeit zu buchen, oder sag es mir unten.", "Nothing is on a project this week. Open a day to book time, or tell me below.")}</p>{/each}
      </section>
      <section class="card">
        <h2 class="ct"><Icon name="files" />{t("Projekte", "Projects")}{#if me.more.hr || me.more.lead}<button class="lk end" onclick={() => (project = "new")}>{t("Neues Projekt", "New project")}</button>{/if}</h2>
        <div class="rows">
          {#each all.value?.projects ?? [] as p (p.id)}
            <button class="row" onclick={() => (project = p)}><span class="mid"><span class="cut">{p.name}</span><small>{[p.customer, p.billable ? t("wird abgerechnet", "billable") : t("intern", "internal")].filter(Boolean).join(", ")}</small></span><Icon name="arrow" size={13} /></button>
          {:else}<p class="mute pad">{t("Noch keine. Wenn ihr Eigen ERP nutzt, kommen sie von dort von selbst.", "None yet. If you use Eigen ERP, they come from there by themselves.")}</p>{/each}
        </div>
      </section>
    </div>
  {/if}
</div>

{#if picked}<DaySheet day={picked} {person} hr={!!me.more.hr} onclose={() => ((tapped = undefined), at.query.get("day") && go(link(from), true))} ondone={() => (sheet.again(), open.again())} />
{:else if at.query.get("account")}<HoursSheet {me} {person} onclose={() => go(link(from), true)} ondone={() => (sheet.again(), open.again())} />{/if}
{#if table}<HoursTable {person} name={mine ? undefined : who?.name} all={!!me.more.hr} onclose={() => (table = false)} />{/if}
{#if project}<ProjectSheet project={project === "new" ? undefined : project} may={me.more.hr || me.more.lead} onclose={() => (project = undefined)} ondone={all.again} />{/if}

<style>
  .tall {
    height: 420px;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 8px;
  }
  .who .chip {
    padding-left: 6px;
  }
  .sel {
    background: var(--ink);
    color: var(--bg-page);
  }
  .cal {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 8px 16px;
    margin-top: 16px;
  }
  .cal .lk {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .since {
    margin-bottom: 8px;
  }
  .bals {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
  }
  .bal {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: var(--h-l);
    padding: 0 16px;
    border-radius: var(--r-pill);
    background: var(--field);
    color: var(--ink);
    font-size: var(--t-body);
    font-weight: 500;
    text-decoration: none;
    font-variant-numeric: tabular-nums;
    transition: background var(--d1) var(--ease);
  }
  .bal:hover {
    background: var(--tint2);
  }
  .look {
    flex-wrap: nowrap;
    align-items: center;
    gap: 10px;
  }
  .look span {
    flex: 1;
  }
  .early,
  .yes {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 24px;
  }
  .yes {
    padding-bottom: var(--s5);
  }
  .week {
    display: grid;
    margin: 0 -12px;
  }
  .day {
    display: grid;
    grid-template-columns: 4rem minmax(0, 1fr) 6rem;
    gap: 16px;
    align-items: start;
    width: 100%;
    padding: 13px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    text-align: left;
    transition: background var(--d1) var(--ease);
  }
  .day:hover {
    background: var(--tint-ink);
  }
  .n {
    display: flex;
    align-items: baseline;
    gap: 7px;
  }
  .today .n b {
    text-decoration: underline;
    text-decoration-thickness: 2px;
    text-underline-offset: 5px;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  .pic {
    padding-top: 3px;
  }
  .off {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .h {
    display: grid;
    justify-items: end;
    font-variant-numeric: tabular-nums;
  }
  .lines {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    margin: -4px 124px 10px 92px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .warn {
    flex-wrap: nowrap;
    gap: 8px;
    color: var(--ink);
  }
  .warn :global(svg) {
    margin-top: 3px;
  }
  .p {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 6px 12px;
    margin-bottom: 14px;
    font-variant-numeric: tabular-nums;
  }
  .p small {
    margin-left: 8px;
  }
  .p > i {
    grid-column: 1 / -1;
    height: 8px;
    border-radius: 99px;
    background: var(--field);
  }
  .p > i > i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--light);
    transform-origin: left;
    animation: growx 0.7s var(--ease) both;
    animation-delay: calc(var(--i) * 80ms);
  }
  .row .mid {
    display: grid;
  }
  .row > :global(svg) {
    color: var(--mute);
  }
  .pad {
    padding: 0 12px;
  }
  .ct button {
    border: 0;
    background: none;
    padding: 0;
  }
  @media (max-width: 45em) {
    .day {
      grid-template-columns: 1fr auto;
      gap: 8px 12px;
    }
    .pic {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    .h {
      grid-auto-flow: column;
      align-items: baseline;
      gap: 8px;
    }
    .lines {
      margin: -4px 12px 10px;
    }
  }
</style>
