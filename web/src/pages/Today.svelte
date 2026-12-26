<script lang="ts">
  // The day at a glance: what waits for this person, their own day, their
  // leave, and who is not here.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, day, daysTo, Doing, first, later, list as names, net, t, tell, type Data, type Me } from "@cell/app";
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
  const n = $derived(waits.length + (made.value?.length ?? 0));
  // A link in a mail or on another page may name what is settled by now.
  const named = at.query.get("wait");
  let settled = $state<boolean>();
  $effect(() => {
    if (v && settled === undefined) settled = !!named && !waits.some((w) => w.id === named);
  });
  const words = [t("Nichts", "Nothing"), t("Eine Sache", "One thing"), t("Zwei Dinge", "Two things"), t("Drei Dinge", "Three things"), t("Vier Dinge", "Four things"), t("Fünf Dinge", "Five things"), t("Sechs Dinge", "Six things")];
  const says = $derived(
    v?.sick ? t("Gute Besserung.", "Get well soon.") : !n ? t("Hier wartet nichts auf dich.", "Nothing is waiting for you.") : `${words[n] ?? t(`${n}\u00a0Dinge`, `${n}\u00a0things`)} ${n === 1 ? t("wartet auf dich.", "is waiting for you.") : t("warten auf dich.", "are waiting for you.")}`,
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
  const run = (f: () => Promise<unknown>, says?: string) => doing.do(async () => ((await f()) && says && tell(says, { undo: true }), today.again()));
  const right = () => run(() => api.tellDay({ day: d!.day, work: d!.proposed!.work, break: d!.proposed!.break, lines: d!.proposed!.lines.map((l) => ({ project: l.project, minutes: l.minutes, note: l.note || undefined })) }), t("Danke, der Tag zählt.", "Thank you, the day counts."));
</script>

<div class="page">
  <header class="head">
    <p class="eyebrow">{new Intl.DateTimeFormat(t("de-DE", "en-GB"), { weekday: "long", day: "numeric", month: "long" }).format(tick)}</p>
    <h1 class="headline">{hello}, {first(me.person.name)}. {#if v}<span class="says1">{says}</span>{/if}</h1>
  </header>

  {#if today.fault && net.away}<div class="cols"><Away /></div>
  {:else if today.fault}<Fault fault={today.fault} again={today.again} />
  {:else if !v}<div class="cols"><div class="wait tall"></div><div class="wait tall"></div></div>
  {:else}
    <div class="cols">
      <div class="stack">
        {#each made.value ?? [] as p (p.id)}<section class="card ready"><Proposal {p} again={() => (made.again(), today.again())} /></section>{/each}
        {#if settled && n}<p class="card settled" role="status"><Icon name="check" size={16} />{t("Was du öffnen wolltest, ist schon erledigt. Das hier wartet noch.", "What you wanted to open is settled already. This is what still waits.")}</p>{/if}
        {#if waits.length}<Waiting {waits} again={today.again} />{/if}
        {#if !n && !v.sick}
          <section class="card"><Empty mood="happy" title={t("Alles erledigt", "All done")} text={t("Wenn etwas eine Entscheidung braucht, steht es hier, mit einer Empfehlung dazu.", "When something needs a decision, it stands here with a recommendation.")} /></section>
        {/if}
        {#if v.asked.length}<Asked asked={v.asked} />{/if}
        {#if v.did.length}
          <section class="card">
            <h2 class="ct"><Icon name="ai" />{t("Schon für dich erledigt", "Already done for you")}{#if v.did.length > 5 && !whole}<button class="lk end" onclick={() => (whole = true)}>{t(`Alle ${v.did.length}`, `All ${v.did.length}`)}</button>{/if}</h2>
            <ul class="did">{#each whole ? v.did : v.did.slice(0, 5) as x, i (i)}<li><Icon name="check" size={14} /><span>{x.words}</span><small>{day(x.at)}</small></li>{/each}</ul>
          </section>
        {/if}
      </div>

      <div class="stack">
        {#if v.shift && !v.sick}<NextShift shift={v.shift} />{/if}
        {#if d}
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
            {:else if d.away}
              <p class="t-title">{kind(d.away)}</p>
              <p class="says">{v.next ? t(`Bis ${longDay(v.next.last || v.next.first)}. ${["leave", "special", "comp"].includes(d.away) ? "Genieß es, hier" : "Hier"} läuft alles weiter.`, `Until ${longDay(v.next.last || v.next.first)}. ${["leave", "special", "comp"].includes(d.away) ? "Enjoy it, everything" : "Everything"} goes on here.`) : t("Hier läuft alles weiter.", "Everything goes on here.")}</p>
            {:else if d.state === "free" && !told.length}
              <p class="t-title">{holiday(d.holiday) || t("Heute hast du frei", "You are off today")}</p>
              <p class="says">{t("Falls du trotzdem arbeitest, sag mir kurz Bescheid.", "Should you work anyway, just tell me.")}</p>
              <div class="acts"><button class="b l" disabled={doing.now} onclick={() => run(() => api.startWork({}))}>{t("Ich fange doch an", "I am starting anyway")}</button></div>
            {:else}
              <p class="t-num">{told.length ? hours(running || kept.length ? sofar : d.minutes) : over ? hours(shown.reduce((a, s) => a + s.to - s.from, 0)) : `${clock(work[0]?.from ?? 540)} ${t("Uhr", "")}`}</p>
              <p class="says sub">
                {#if running}{t(`Du arbeitest seit ${clock(work.at(-1)!.from)} Uhr.`, `Working since ${clock(work.at(-1)!.from)}.`)}
                {:else if told.length}{d.confirmed ? t("Steht so im Buch.", "It is on the books.") : t("Heute gearbeitet.", "Worked today.")}
                {:else if over && d.shift}{t("So steht es im Plan. Stimmt das für heute?", "That is what the plan says. Is that right for today?")}
                {:else if d.shift}{t("Dann beginnt deine Schicht.", "That is when your shift begins.")}
                {:else if over}{d.proposed?.usual ? t("So sieht dein Tag sonst aus. Stimmt das für heute?", "That is how your day usually looks. Is that right for today?") : t("Das ergibt sich aus deinen Stunden. Stimmt das für heute?", "That follows from your hours. Is that right for today?")}
                {:else if d.proposed?.usual}{t("So fängst du sonst an.", "That is when you usually start.")}
                {:else}{t("Drück einfach, wenn du anfängst. Nach ein paar Tagen kenne ich deine Zeiten.", "Just press when you start. After a few days I know your hours.")}{/if}
              </p>
              <DayBar work={shown} idea={!told.length} {running} {now} range={axis([...shown, { from: Math.min(now, 1200), to: Math.min(now, 1380) }])} ticks height={18} />
              {#if !told.length && over}{#each d.proposed?.lines ?? [] as l (l.project)}<p class="says small">{t(`${hours(l.minutes)} davon auf ${l.name}, wie an den meisten Tagen.`, `${hours(l.minutes)} of it on ${l.name}, as on most days.`)}</p>{/each}{/if}
              <div class="acts">
                {#if running}
                  <button class="b p l" disabled={doing.now} onclick={() => run(() => api.stopWork({}), t("Schönen Feierabend!", "Enjoy your evening!"))}><Icon name="stop" size={14} />{t("Feierabend", "Done for today")}</button>
                {:else if !told.length && over}
                  <button class="b p l" disabled={doing.now} onclick={right}><Icon name="check" size={14} />{t("Stimmt so", "That is right")}</button>
                {:else if !d.confirmed}
                  <button class="b p l" disabled={doing.now} onclick={() => run(() => api.startWork({}))}>{told.length ? t("Weiter geht es", "Back to work") : t("Ich fange an", "I am starting")}</button>
                {/if}
                <button class="b l" onclick={() => (sheet = "day")}>{told.length ? t("Ändern", "Change") : t("War anders", "It was different")}</button>
                <a class="b q l" href="/time?day={add(d.day, -1)}">{t("Gestern ändern", "Change yesterday")}</a>
              </div>
              {#if v.home}<HomeToday day={d.day} now={v.home.now} again={today.again} />{/if}
            {/if}
            <hr />
            <dl class="nums">
              <div><dt>{t("Dein Zeitkonto", "Your time account")}</dt><dd><a href="/time?account=1">{account(v.balance)}</a></dd></div>
              <div><dt>{t("Als Nächstes frei", "Off next")}</dt><dd class:none={!v.next}>{v.next ? span(v.next.first, v.next.last) : t("Noch nichts geplant", "Nothing planned yet")}{#if v.next?.state === "asked"}{" "}<small class="askd">{t("angefragt", "asked for")}</small>{/if}</dd></div>
            </dl>
          </section>

          <section class="card">
            <h2 class="ct"><Icon name="sun" />{t(`Dein Urlaub ${v.leave.year}`, `Your leave in ${v.leave.year}`)}<span class="end">{v.leave.unsure ? t("Rest noch offen", "rest not known yet") : `${days(Math.max(0, v.leave.free))} ${t("übrig", "left")}`}</span></h2>
            <Beads y={v.leave} />
            <div class="acts gap">
              <button class="b l" onclick={() => (sheet = "leave")}>{t("Frei nehmen", "Take time off")}</button>
              {#if !v.sick}<button class="b l" onclick={() => (sheet = "sick")}>{t("Ich bin krank", "I am ill")}</button>{/if}
              <button class="b q l" onclick={() => (sheet = "hurt")}>{me.more.hr || me.more.lead ? t("Jemand hat sich verletzt", "Somebody got hurt") : t("Ich habe mich verletzt", "I got hurt")}</button>
            </div>
          </section>
        {:else if v.aside && !me.more.hr}
          <section class="card"><p class="t-title">{t("Du bist hier als jemand von außen eingetragen", "You are entered here as somebody from outside")}</p><p class="says">{t("Urlaub und Arbeitszeit gibt es deshalb für dich hier nicht. Bist du doch angestellt, sag es dem Menschen, der sich um Personal kümmert.", "So there is no leave and no working time for you here. If you are employed after all, tell whoever looks after people.")}</p></section>
        {:else if v.new}
          <section class="card"><p class="t-title">{t("Willkommen!", "Welcome!")}</p><p class="says">{t("Dein erster Tag und deine Stunden sind noch nicht eingetragen. Sobald das jemand erledigt hat, siehst du hier deinen Urlaub und deine Zeiten.", "Your first day and hours are not entered yet. Once someone has done that, you see your leave and your times here.")}</p></section>
        {/if}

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
      </div>
    </div>
  {/if}
</div>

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
  .says + .acts,
  .gap {
    margin-top: 16px;
  }
  :global(.ticks) + .acts {
    margin-top: 34px;
  }
  hr {
    margin: 20px 0 16px;
    border: 0;
    border-top: 1px solid var(--field);
  }
  .nums {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 16px;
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
  /* The greeting and what waits each stay in one piece. */
  .says1 {
    display: inline-block;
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
