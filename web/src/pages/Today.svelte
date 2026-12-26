<script lang="ts">
  // What people come here for, in the order they ask it: is there something for
  // me to do (the headline, then the cards), I want something (the deeds), what
  // is my day like, what was done for me, how much leave and time do I have,
  // who is around.
  import { MediaQuery } from "svelte/reactivity";
  import Icon from "@cell/ui/Icon.svelte";
  import { at, day, daysTo, Doing, first, later, list as names, net, t, tell, type Data, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import type { Proposal as P } from "@cell/app";
  import { api, type Today } from "../api.ts";
  import Beads from "../parts/Beads.svelte";
  import DayBar, { axis } from "../parts/DayBar.svelte";
  import AccidentSheet from "../parts/accident/AccidentSheet.svelte";
  import DaySheet from "../parts/DaySheet.svelte";
  import HomeToday from "../parts/HomeToday.svelte";
  import LeaveSheet from "../parts/LeaveSheet.svelte";
  import NextShift from "../parts/NextShift.svelte";
  import SickSheet from "../parts/SickSheet.svelte";
  import Asked from "../parts/Asked.svelte";
  import Away from "../parts/Away.svelte";
  import Waiting from "../parts/Waiting.svelte";
  import { account, add, clock, days, dayName, holiday, hours, iso, kind, longDay, span, welcome } from "../words.ts";

  let { me, today, made, waits }: { me: Me; today: Data<Today>; /** What the agent laid down for a yes. */ made: Data<P[]>; waits: Today["waits"] } = $props();
  const v = $derived(today.value);
  let whole = $state(false);
  let sheet = $state<"sick" | "end" | "leave" | "day" | "hurt">();
  const doing = new Doing();

  let tick = $state(new Date());
  $effect(() => {
    const i = setInterval(() => (tick = new Date()), 30e3);
    return () => clearInterval(i);
  });
  const now = $derived(tick.getHours() * 60 + tick.getMinutes());
  const hello = $derived(now < 5 * 60 ? t("Hallo", "Hello") : now < 11 * 60 ? t("Guten Morgen", "Good morning") : now < 18 * 60 ? t("Hallo", "Hello") : t("Guten Abend", "Good evening"));
  const n = $derived(waits.filter((w) => !w.later).length + (made.value?.length ?? 0));
  /** Beside each other, what waits and how things are; below each other the day comes before what was done. */
  const wide = new MediaQuery("min-width: 67.51em");
  // A link in a mail or on another page may name what is settled by now.
  const named = at.query.get("wait");
  let settled = $state<boolean>();
  $effect(() => {
    if (v && settled === undefined) settled = !!named && !waits.some((w) => w.id === named);
  });
  const words = [t("Nichts", "Nothing"), t("Eine Sache", "One thing"), t("Zwei Dinge", "Two things"), t("Drei Dinge", "Three things"), t("Vier Dinge", "Four things"), t("Fünf Dinge", "Five things"), t("Sechs Dinge", "Six things")];
  const says = $derived(
    v?.sick ? t("Gute Besserung.", "Get well soon.") : !n ? t("Nichts wartet auf dich.", "Nothing is waiting for you.") : `${words[n] ?? t(`${n}\u00a0Dinge`, `${n}\u00a0things`)} ${n === 1 ? t("wartet auf dich.", "is waiting for you.") : t("warten auf dich.", "are waiting for you.")}`,
  );

  const d = $derived(v?.new || v?.aside ? undefined : v?.day);
  // What was pressed without a connection shows at once, with the time it was pressed.
  const kept = $derived(later.inputs.filter((x) => !x.wrong && (x.op === "startWork" || x.op === "stopWork") && iso(new Date(x.at)) === d?.day));
  const told = $derived(
    kept.reduce((l, x) => {
      const at = new Date(x.at), min = at.getHours() * 60 + at.getMinutes();
      return x.op === "startWork" ? [...l, { from: min, to: min }] : l.length ? [...l.slice(0, -1), { from: l.at(-1)!.from, to: min }] : l;
    }, d?.work ?? []),
  );
  const work = $derived(told.length ? told : (d?.proposed?.work ?? []));
  const running = $derived(kept.length ? kept.at(-1)!.op === "startWork" : !!d?.running);
  const shown = $derived(running && work.length ? [...work.slice(0, -1), { from: work.at(-1)!.from, to: Math.max(now, work.at(-1)!.from) }] : work);
  const sofar = $derived(shown.reduce((a, s) => a + s.to - s.from, 0) - (d?.break ?? 0));
  const over = $derived(!!d?.proposed?.work.length && now >= d.proposed.work.at(-1)!.to - 15);
  /** The day in one line, as far as no card below says it. */
  const line = $derived.by(() => {
    const date = new Intl.DateTimeFormat(t("de-DE", "en-GB"), { weekday: "long", day: "numeric", month: "long" }).format(tick);
    if (!d || v?.sick) return date + ".";
    if (running) return t(`${date}. Du arbeitest seit ${clock(work.at(-1)!.from)} Uhr.`, `${date}. Working since ${clock(work.at(-1)!.from)}.`);
    if (d.away) return `${date}. ${v?.next ? t(`${kind(d.away)} bis ${longDay(v.next.last || v.next.first)}.`, `${kind(d.away)} until ${longDay(v.next.last || v.next.first)}.`) : `${kind(d.away)}.`}`;
    if (d.state === "free" && !told.length) return d.holiday ? t(`${date}. ${holiday(d.holiday)}, du hast frei.`, `${date}. ${holiday(d.holiday)}, you are off.`) : t(`${date}. Heute hast du frei.`, `${date}. You are off today.`);
    return date + ".";
  });
  /** There is a day to show: hours, or a sickness. */
  const busy = $derived(!!d && (!!v?.sick || (!d.away && (d.state !== "free" || !!told.length))));
  const run = (f: () => Promise<unknown>, says?: string) => doing.do(async () => ((await f()) && says && tell(says, { undo: true }), today.again()));
  const right = () => run(() => api.tellDay({ day: d!.day, work: d!.proposed!.work, break: d!.proposed!.break, lines: d!.proposed!.lines.map((l) => ({ project: l.project, minutes: l.minutes, note: l.note || undefined })) }), t("Danke, der Tag zählt.", "Thank you, the day counts."));
</script>

<div class="page">
  <header class="head">
    <p class="eyebrow">{hello}, {first(me.person.name)}.</p>
    <h1 class="headline">{#if v}{says}{:else}{t("Heute", "Today")}{/if}</h1>
    <p class="line"><i class="dot" class:on={running || (v && !n)} class:soon={waits.some((w) => w.urgent)}></i>{line}</p>
    {#if v}
      <nav class="acts deeds" aria-label={t("Was möchtest du tun?", "What would you like to do?")}>
        {#if d && !v.sick && !d.away && busy}{@render clocks(d)}{/if}
        {#if d}
          <button class="b" onclick={() => (sheet = "leave")}><Icon name="sun" size={15} />{t("Frei nehmen", "Take time off")}</button>
          {#if !v.sick}<button class="b" onclick={() => (sheet = "sick")}><Icon name="moon" size={15} />{t("Krank melden", "Say I am ill")}</button>{/if}
          <button class="b" onclick={() => (sheet = "hurt")}><Icon name="shield" size={15} />{t("Unfall melden", "Report an accident")}</button>
        {/if}
        {#if me.more.hr}<a class="b" href="/people?hire=1"><Icon name="user" size={15} />{t("Jemanden einstellen", "Hire someone")}</a>
        {:else if me.more.lead && me.more.plan}<a class="b" href="/plan"><Icon name="calendar" size={15} />{t("Schichten planen", "Plan shifts")}</a>{/if}
        {#if d && !v.sick && !d.away && !busy}{@render clocks(d)}{/if}
      </nav>
    {/if}
  </header>

  {#if today.fault && net.away}<div class="cols"><Away /></div>
  {:else if today.fault}<Fault fault={today.fault} again={today.again} />
  {:else if !v}<div class="cols"><div class="wait tall"></div><div class="wait tall"></div></div>
  {:else}
    {@const past = v.asked.length + v.did.length > 0}
    <div class="cols">
      <div class="stack">
        {#each made.value ?? [] as p (p.id)}<section class="card ready"><Proposal {p} again={() => (made.again(), today.again())} /></section>{/each}
        {#if settled && n}<p class="card settled" role="status"><Icon name="check" size={16} />{t("Was du öffnen wolltest, ist schon erledigt. Das hier wartet noch.", "What you wanted to open is settled already. This is what still waits.")}</p>{/if}
        {#if waits.length}<Waiting {waits} quiet={!!made.value?.length} again={today.again} />{/if}
        {#if wide.current}{#if past}{@render done(v)}{:else if d}{@render own(v)}{:else if !waits.length && !made.value?.length}<section class="card"><Empty mood="happy" title={t("Hier steht, was dich braucht", "What needs you stands here")} text={t("Wenn etwas eine Entscheidung braucht, steht es hier, mit einer Empfehlung dazu.", "When something needs a decision, it stands here with a recommendation.")} /></section>{/if}{/if}
      </div>

      <div class="stack">
        {#if v.shift && !v.sick}<NextShift shift={v.shift} />{/if}
        {#if d && busy}{@render mine(v, d)}
        {:else if v.aside && !me.more.hr}
          <section class="card"><p class="t-title">{t("Du bist hier als jemand von außen eingetragen", "You are entered here as somebody from outside")}</p><p class="says">{t("Urlaub und Arbeitszeit gibt es deshalb für dich hier nicht. Bist du doch angestellt, sag es dem Menschen, der sich um Personal kümmert.", "So there is no leave and no working time for you here. If you are employed after all, tell whoever looks after people.")}</p></section>
        {:else if v.new}
          <section class="card"><p class="t-title">{t("Willkommen!", "Welcome!")}</p><p class="says">{t("Dein erster Tag und deine Stunden sind noch nicht eingetragen. Sobald das jemand erledigt hat, siehst du hier deinen Urlaub und deine Zeiten.", "Your first day and hours are not entered yet. Once someone has done that, you see your leave and your times here.")}</p></section>
        {/if}
        {#if !wide.current && past}{@render done(v)}{/if}
        {#if d && !(wide.current && !past)}{@render own(v)}{/if}
        {@render folk(v)}
      </div>
    </div>
  {/if}
</div>

{#snippet clocks(d: Today["day"])}
  {#if running}<button class="b" class:p={!n} disabled={doing.now} onclick={() => run(() => api.stopWork({}), t("Schönen Feierabend!", "Enjoy your evening!"))}><Icon name="stop" size={14} />{t("Feierabend", "Done for today")}</button>
  {:else if !d.confirmed && (told.length || !over)}<button class="b" class:p={!n && busy} disabled={doing.now} onclick={() => run(() => api.startWork({}))}><Icon name="clock" size={15} />{told.length ? t("Weiter geht es", "Back to work") : busy ? t("Ich fange an", "I am starting") : t("Ich fange doch an", "I am starting anyway")}</button>{/if}
{/snippet}

{#snippet done(v: Today)}
  {#if v.asked.length}<Asked asked={v.asked} />{/if}
  {#if v.did.length}
    <section class="card">
      <h2 class="ct"><Icon name="ai" />{t("Schon für dich erledigt", "Already done for you")}{#if v.did.length > 3 && !whole}<button class="lk end" onclick={() => (whole = true)}>{t(`Alle ${v.did.length}`, `All ${v.did.length}`)}</button>{/if}</h2>
      <ul class="did">{#each whole ? v.did : v.did.slice(0, 3) as x, i (i)}<li><Icon name="check" size={14} /><span>{x.words}</span><small>{day(x.at)}</small></li>{/each}</ul>
    </section>
  {/if}
{/snippet}

{#snippet mine(v: Today, d: Today["day"])}
  <section class="card">
    <h2 class="ct"><Icon name="clock" />{t("Dein Tag", "Your day")}<a class="lk end" href="/time">{t("Zur Woche", "To the week")}</a></h2>
    {#if v.sick}
      <p class="t-title">{t("Du bist krank gemeldet", "You are reported ill")}</p>
      {#if v.sick.told}<p class="told"><Icon name="check" size={14} />{v.sick.told}</p>{/if}
      <p class="says">
        {t(`Seit ${day(v.sick.first)}.`, `Since ${day(v.sick.first)}.`)}
        {#if v.sick.doctorTo}{t(`Krankgeschrieben bis ${longDay(v.sick.doctorTo)}.`, `Signed off until ${longDay(v.sick.doctorTo)}.`)}
        {:else if v.sick.doctorBy}{t(`Eine Krankschreibung brauchst du erst ab ${longDay(v.sick.doctorBy)}.`, `You need a doctor's note only from ${longDay(v.sick.doctorBy)}.`)}{/if}
      </p>
      {#each v.sick.says ?? [] as s (s)}<p class="says small">{s}</p>{/each}
      <div class="acts"><button class="b p l" disabled={doing.now} onclick={() => doing.do(async () => { const s = await api.recovered({}); if (s) tell(welcome(s), { undo: true }); today.again(); })}>{t("Ich bin wieder da", "I am back")}</button>{#if !v.sick.last}<button class="b l" onclick={() => (sheet = "end")}>{t("Letzten Tag sagen", "Say the last day")}</button>{/if}</div>
    {:else}
      <p class="t-num">{told.length ? hours(running || kept.length ? sofar : d.minutes) : over ? hours(shown.reduce((a, s) => a + s.to - s.from, 0)) : `${clock(work[0]?.from ?? 540)} ${t("Uhr", "")}`}</p>
      <p class="says sub">
        {#if running}{t("Bis jetzt gearbeitet.", "Worked so far.")}
        {:else if told.length}{d.confirmed ? t("Steht so im Buch.", "It is on the books.") : t("Heute gearbeitet.", "Worked today.")}
        {:else if over && d.shift}{t("So steht es im Plan. Stimmt das für heute?", "That is what the plan says. Is that right for today?")}
        {:else if d.shift}{t("Dann beginnt deine Schicht.", "That is when your shift begins.")}
        {:else if over}{d.proposed?.usual ? t("So sieht dein Tag sonst aus. Stimmt das für heute?", "That is how your day usually looks. Is that right for today?") : t("Das ergibt sich aus deinen Stunden. Stimmt das für heute?", "That follows from your hours. Is that right for today?")}
        {:else if d.proposed?.usual}{t("So fängst du sonst an.", "That is when you usually start.")}
        {:else}{t("Drück oben, wenn du anfängst. Nach ein paar Tagen kenne ich deine Zeiten.", "Press above when you start. After a few days I know your hours.")}{/if}
      </p>
      <DayBar work={shown} idea={!told.length} {running} {now} range={axis([...shown, { from: Math.min(now, 1200), to: Math.min(now, 1380) }])} ticks height={18} />
      {#if !told.length && over}{#each d.proposed?.lines ?? [] as l (l.project)}<p class="says small">{t(`${hours(l.minutes)} davon auf ${l.name}, wie an den meisten Tagen.`, `${hours(l.minutes)} of it on ${l.name}, as on most days.`)}</p>{/each}{/if}
      <div class="acts">
        {#if !told.length && over}<button class="b l" class:p={!n} disabled={doing.now} onclick={right}><Icon name="check" size={14} />{t("Den Tag bestätigen", "Confirm the day")}</button>{/if}
        <button class="b l" onclick={() => (sheet = "day")}>{told.length ? t("Ändern", "Change") : t("War anders", "It was different")}</button>
        <a class="b q l" href="/time?day={add(d.day, -1)}">{t("Gestern ändern", "Change yesterday")}</a>
      </div>
      {#if v.home}<HomeToday day={d.day} now={v.home.now} again={today.again} />{/if}
    {/if}
  </section>
{/snippet}

{#snippet own(v: Today)}
  <section class="card">
    <h2 class="ct"><Icon name="sun" />{t("Dein Urlaub und deine Zeit", "Your leave and your time")}</h2>
    <dl class="nums">
      <div><dt>{t(`Urlaub ${v.leave.year}`, `Leave in ${v.leave.year}`)}</dt><dd><a href="/leave">{v.leave.unsure ? t("Rest noch offen", "Rest not known yet") : `${days(Math.max(0, v.leave.free))} ${t("übrig", "left")}`}</a></dd></div>
      <div><dt>{t("Als Nächstes frei", "Off next")}</dt><dd class:none={!v.next}>{v.next ? span(v.next.first, v.next.last) : t("Noch nichts", "Nothing yet")}{#if v.next?.state === "asked"}{" "}<small class="askd">{t("angefragt", "asked for")}</small>{/if}</dd></div>
      <div><dt>{t("Zeitkonto heute", "Time account today")}</dt><dd><a href="/time?account=1">{account(v.balance)}</a></dd></div>
    </dl>
    <Beads y={v.leave} words={!!(v.leave.planned || v.leave.asked)} />
  </section>
{/snippet}

{#snippet folk(v: Today)}
  {#if v.away.length || v.coming.length || v.years.length || v.home?.mates.length}
    <section class="card">
      <h2 class="ct"><Icon name="team" />{t("Im Haus", "Around here")}<a class="lk end" href="/team">{t("Wer ist da", "Who is here")}</a></h2>
      <ul class="folk">
        {#each v.years as p (p.id)}<li><Avatar name={p.name} /><span><b>{p.name}</b><small>{t(`Heute ${p.years} ${p.years === 1 ? "Jahr" : "Jahre"} dabei`, `${p.years} ${p.years === 1 ? "year" : "years"} here today`)}</small></span></li>{/each}
        {#each v.coming as p (p.id)}<li><Avatar name={p.name} /><span><b>{p.name}</b><small>{t(`Fängt ${daysTo(p.day!) < 7 && daysTo(p.day!) > 1 ? "am " + dayName(p.day!) : daysTo(p.day!) > 1 ? "am " + longDay(p.day!) : day(p.day!)} an`, `Starts ${daysTo(p.day!) > 1 ? "on " : ""}${day(p.day!)}`)}</small></span></li>{/each}
        {#if v.home?.mates.length}{@const l = v.home.mates.map((p) => (v.home!.mates.length > 1 ? first(p.name) : p.name))}<li><span class="at"><Icon name="home" /></span><span><b>{names(l.length > 4 ? [...l.slice(0, 3), t(`${l.length - 3} weitere`, `${l.length - 3} more`)] : l)}</b><small>{l.length > 1 ? t("Arbeiten heute zu Hause", "Work from home today") : t("Arbeitet heute zu Hause", "Works from home today")}</small></span></li>{/if}
        {#each v.away.slice(0, 6) as p (p.id)}<li><Avatar name={p.name} /><span><b>{p.name}</b><small>{daysTo(p.day!) === 0 ? t("Heute nicht da", "Not here today") : t(`Nicht da bis ${longDay(p.day!)}`, `Away until ${longDay(p.day!)}`)}</small></span></li>{/each}
        {#if v.away.length > 6}<li><a class="lk" href="/team">{t(`Und noch ${v.away.length - 6} nicht da`, `And ${v.away.length - 6} more away`)}</a></li>{/if}
      </ul>
    </section>
  {/if}
{/snippet}

{#if sheet === "sick" || sheet === "end"}<SickSheet open={sheet === "end" ? v?.sick : undefined} onclose={() => (sheet = undefined)} ondone={today.again} />
{:else if sheet === "hurt"}<AccidentSheet {me} onclose={() => (sheet = undefined)} ondone={today.again} />
{:else if sheet === "leave"}<LeaveSheet me={me.more.id} onclose={() => (sheet = undefined)} ondone={today.again} />
{:else if sheet === "day" && d}<DaySheet day={d} onclose={() => (sheet = undefined)} ondone={today.again} />{/if}

<style>
  .told {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 4px 0 6px;
  }
  .told :global(svg) {
    flex: none;
    align-self: center;
  }
  .settled {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .settled > :global(svg) {
    flex: none;
    color: var(--ok);
  }
  .tall {
    height: 320px;
  }
  .did {
    display: grid;
    gap: 10px;
  }
  .did li {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .did :global(svg) {
    align-self: center;
    color: var(--ok);
  }
  .did span {
    flex: 1;
    min-width: 0;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .askd {
    white-space: nowrap;
  }
  .sub {
    margin: 6px 0 18px;
  }
  .says + .acts {
    margin-top: 16px;
  }
  :global(.ticks) + .acts {
    margin-top: 34px;
  }
  .nums {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(7.5rem, 1fr));
    gap: 16px;
    margin-bottom: 20px;
  }
  dt {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  dd {
    margin-top: 2px;
    font-size: var(--t-lead);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .none {
    color: var(--mute);
    font-weight: 500;
  }
  .line {
    display: flex;
    align-items: baseline;
    gap: 10px;
    color: var(--t2);
  }
  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    translate: 0 -0.1em;
    border-radius: 50%;
    background: var(--mute);
  }
  .dot.on {
    background: var(--ok);
  }
  .dot.soon {
    background: var(--warn);
  }
  .deeds {
    margin-top: var(--s4);
  }
  .folk {
    display: grid;
    gap: 14px;
  }
  .folk li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .folk span {
    display: grid;
    min-width: 0;
  }
  .folk .at {
    flex: none;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--field);
  }
</style>
