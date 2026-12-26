<script lang="ts">
  // The shift plan. For who leads a team: the week it wrote, its gaps, and
  // one press to send it. For everybody else: their own shifts, and the team's.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, Doing, go, shortDay, t, talk, tell, type Me } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Plan, type PlanPerson, type Shift } from "../api.ts";
  import Calendar from "../parts/Calendar.svelte";
  import NeedPicture from "../parts/Needs.svelte";
  import NeedSheet from "../parts/NeedSheet.svelte";
  import OwnShifts from "../parts/OwnShifts.svelte";
  import PlanPaper from "../parts/PlanPaper.svelte";
  import ShiftSheet from "../parts/ShiftSheet.svelte";
  import TimesSheet from "../parts/TimesSheet.svelte";
  import WeekPlan from "../parts/WeekPlan.svelte";
  import { change, list, soon, upper, weekOf, type Ask } from "../plan.ts";
  import { add, clock, count, hours, iso, longDay, monday } from "../words.ts";
  let { me }: { me: Me } = $props();
  const today = iso(new Date());
  const team = $derived(at.query.get("team") ?? undefined), week = $derived(at.query.get("week") ?? undefined);
  const plan = data(() => api.getPlan({ team, week }), ["shifts", "plans", "needs", "cannot", "absences", "people", "terms", "freedays"]);
  const v = $derived(plan.value);
  const need = data(async () => (v?.lead ? api.getNeed({ team: v.team }) : undefined), ["needs", "people"]);
  const mine = data(async () => (v && !v.lead ? api.getShifts({}) : undefined), ["shifts", "plans", "cannot", "absences"]);
  const link = (w: string, name = v?.team) => "/plan?" + new URLSearchParams({ ...(name && (team || name !== v?.team) ? { team: name } : {}), week: w });
  const gaps = $derived((v?.shifts ?? []).filter((s) => !s.person && s.day >= today));
  const byHand = $derived(!!v?.shifts.some((s) => s.hand) || !!need.value?.needs.some((n) => Object.keys(n.days ?? {}).some((d) => d >= v!.monday && d <= add(v!.monday, 6))));
  const next = $derived(mine.value?.shifts[0]);
  const headline = $derived.by(() => {
    if (!v) return " ";
    if (!v.lead) return next ? t(`Du arbeitest ${soon(next.day)} von ${clock(next.from)} bis ${clock(next.to)}.`, `You work ${soon(next.day)} from ${clock(next.from)} to ${clock(next.to)}.`) : mine.value ? t("Für dich steht gerade nichts im Plan.", "Nothing is planned for you right now.") : " ";
    if (v.state === "none") return t("Soll ich die Schichten planen?", "Shall I plan the shifts?");
    if (gaps.length === 1) return t(`${upper(soon(gaps[0]!.day, false))} fehlt noch jemand.`, `Somebody is still missing ${soon(gaps[0]!.day, false)}.`);
    if (gaps.length) return t(`${count(gaps.length, { de: "Schicht", en: "shift" }, { de: "Schichten", en: "shifts" })} sind noch offen.`, `${gaps.length} shifts are still open.`);
    return v.shifts.length ? t("Alles ist besetzt.", "Everything is filled.") : t("In dieser Woche arbeitet niemand.", "Nobody works this week.");
  });

  let picked = $state.raw<Shift>(), adding = $state.raw<{ day: string; person?: string }>(), person = $state.raw<PlanPerson>(), needs = $state(false), no = $state.raw<Ask>();
  const doing = new Doing();
  const send = () =>
    doing.do(async () => {
      const first = v!.state !== "out";
      plan.set(await api.publishPlan({ team: v!.team, week: v!.monday }));
      tell(first ? t("Ist unterwegs. Jeder bekommt seine Schichten.", "On its way. Everyone gets their shifts.") : t("Gesagt. Wer etwas Neues hat, bekommt eine Mail.", "Told. Who has something new gets a mail."));
    });
  const move = (s: Shift, to: { person?: string; open?: boolean; day: string }) =>
    doing.do(async () => {
      no = await change((anyway) => api.moveShift({ shift: s.id, ...to, anyway }), (p) => (plan.set(p), (no = undefined), tell(t("Geändert.", "Changed."), { undo: true })));
    });
  const anew = () => doing.do(async () => (plan.set(await api.rewritePlan({ team: v!.team, week: v!.monday })), tell(t("Neu geschrieben.", "Written anew."), { undo: true })));
  const yes = () => doing.do(async () => (await api.keepNeed({ team: v!.team, needs: need.value!.needs }), await plan.again(), await need.again(), tell(t("Gut. Der Plan für die nächsten Wochen steht schon.", "Good. The plan for the next weeks is written."), { undo: true })));
  const lead = $derived(!!v?.lead);
  const late = $derived(!!v?.tellBy && v.tellBy < today);
</script>

<div class="page">
  <header class="head headrow">
    <div>
      <p class="eyebrow">{v ? (v.lead ? t(`Plan für ${v.team}`, `Plan for ${v.team}`) + (v.state === "none" ? "" : `, ${weekOf(v.monday)}`) : t("Dein Plan", "Your plan")) : " "}</p>
      <h1 class="headline">{headline}</h1>
    </div>
    {#if v && lead && v.state !== "none"}{@render weeks(v)}{/if}
  </header>

  {#if v && lead && v.teams.length > 1}
    <div class="who" role="group" aria-label={t("Welches Team?", "Which team?")}>{#each v.teams as x (x.name)}<button class="chip" class:sel={x.name === v.team} aria-pressed={x.name === v.team} onclick={() => go(`/plan?${new URLSearchParams({ team: x.name, ...(week ? { week } : {}) })}`)}>{x.name}</button>{/each}</div>
  {/if}

  {#if plan.fault}<Fault fault={plan.fault} again={plan.again} />
  {:else if !v}<div class="wait tall"></div>
  {:else if lead && v.state === "none"}
    {#if need.fault}<Fault fault={need.fault} again={need.again} />
    {:else if !need.value}<div class="wait tall"></div>
    {:else if !need.value.needs.length}<section class="card"><Empty mood="think" title={t("Hier arbeitet noch niemand mit festen Stunden", "Nobody works here with set hours yet")} text={t("Sobald Stunden eingetragen sind, schlage ich vor, wie viele es wann braucht.", "Once hours are entered I suggest how many it takes when.")} /></section>
    {:else}
      <section class="card first">
        <div class="stack">
          <p class="t-title">{need.value.guess === "days" ? t("So habt ihr zuletzt gearbeitet", "This is how you worked lately") : t("So viele wären es nach euren Verträgen", "That is how many it would be by your contracts")}</p>
          <p class="says">{need.value.guess === "days" ? t("Stimmt das Bild, schreibe ich daraus jede Woche den Plan: mit Urlaub, Ruhezeiten und vereinbarten Stunden. Du schaust drüber und schickst ihn los.", "If the picture is right I write the plan from it every week: with time off, rest and agreed hours. You look it over and send it.") : t("Noch hat niemand Arbeitszeiten bestätigt, deshalb rate ich. Sag mir, wie viele wann da sein sollen, dann schreibe ich jede Woche den Plan.", "Nobody has confirmed working times yet, so I am guessing. Tell me how many should be there when, and I write the plan every week.")}</p>
          <div class="acts">
            {#if need.value.guess === "days"}<button class="b p l" disabled={doing.now} onclick={yes}>{t("Ja, so passt es", "Yes, that is right")}</button><button class="b l" onclick={() => (needs = true)}>{t("Anpassen", "Adjust")}</button>
            {:else}<button class="b p l" onclick={() => (needs = true)}>{t("Zeiten sagen", "Say the times")}</button>{/if}
          </div>
          <p class="small mute">{t("Arbeitet ihr nicht in Schichten, brauchst du hier nichts zu tun.", "If you do not work in shifts, there is nothing to do here.")}</p>
        </div>
        <div><NeedPicture needs={need.value.needs} /></div>
      </section>
    {/if}
  {:else if lead}
    {#if v.state === "draft" && v.shifts.length}
      <section class="card need send">
        <div><p class="t-title">{gaps.length ? t("Der Plan steht, bis auf die Lücken", "The plan is written, except for the gaps") : t("Der Plan ist fertig", "The plan is ready")}</p><p class="says">{late ? t("Das Team kennt ihn noch nicht. Wer weniger als vier Tage vorher davon erfährt, darf Nein sagen.", "The team does not know it yet. Who hears of it less than four days ahead may say no.") : t(`Das Team sieht ihn erst, wenn du ihn schickst. Bis ${longDay(v.tellBy!)} ist es früh genug.`, `The team sees it only once you send it. Until ${longDay(v.tellBy!)} is early enough.`)}</p></div>
        <div class="acts"><button class="b p l" disabled={doing.now} onclick={send}><Icon name="mail" size={14} />{t("Dem Team schicken", "Send to the team")}</button></div>
      </section>
    {:else if v.tell.length}
      <section class="card need send">
        <div><p class="t-title">{t(`${list(v.tell)} ${v.tell.length === 1 ? "weiß" : "wissen"} noch nichts davon`, `${list(v.tell)} ${v.tell.length === 1 ? "does" : "do"} not know yet`)}</p><p class="says">{t("Der Plan hat sich geändert. Eine Mail sagt jedem, was für ihn neu ist.", "The plan has changed. A mail tells everyone what is new for them.")}</p></div>
        <div class="acts"><button class="b p l" disabled={doing.now} onclick={send}><Icon name="mail" size={14} />{t("Jetzt sagen", "Tell them now")}</button></div>
      </section>
    {/if}
    {#if v.says}<p class="says">{v.says}</p>{/if}
    {#if no}
      <section class="card need"><Fault fault={no.fault} small><div class="acts">{#if no.anyway}<button class="b p" disabled={doing.now} onclick={() => doing.do(no!.anyway!)}>{t("Trotzdem eintragen", "Enter it anyway")}</button>{/if}<button class="b" onclick={() => (no = undefined)}>{t("Nichts ändern", "Leave it as it is")}</button></div></Fault></section>
    {/if}
    {@render ahead(v)}
    <section class="card">
      <WeekPlan plan={v} {me} onpick={(s) => (picked = s)} onperson={(p) => (person = p)} onadd={(day, p) => (adding = { day, person: p })} onmove={move} />
      <div class="acts under">
        {#if add(v.monday, 6) >= today}<button class="b wide" onclick={() => (adding = { day: v.monday > today ? v.monday : today })}><Icon name="plus" size={13} />{t("Schicht dazu", "Add a shift")}</button>{/if}
        <button class="b" onclick={() => (needs = true)}><Icon name="sliders" size={13} />{t("Wie viele es braucht", "How many it takes")}</button>
        <button class="b" onclick={() => print()}><Icon name="files" size={13} />{t("Drucken", "Print")}</button>
        {#if v.state === "draft" && byHand}<button class="b q" disabled={doing.now} onclick={anew}>{t("Meine Änderungen verwerfen", "Drop my changes")}</button>{/if}
        <Calendar />
        <button class="b q round end" aria-label={t("Dazu etwas fragen", "Ask about this")} title={t("Dazu etwas fragen", "Ask about this")} onclick={() => talk.begin({ ref: "plan", label: t(`Plan ${v.team}, ${weekOf(v.monday)}`, `Plan ${v.team}, ${weekOf(v.monday)}`) })}><Icon name="ai" size={15} /></button>
      </div>
    </section>
    <p class="small t2 sum">{t(`In dieser Woche ${hours(v.people.reduce((a, p) => a + (p.planned ?? 0), 0))} geplant, ${hours(v.people.reduce((a, p) => a + (p.due ?? 0), 0))} vereinbart.`, `In this week ${hours(v.people.reduce((a, p) => a + (p.planned ?? 0), 0))} planned, ${hours(v.people.reduce((a, p) => a + (p.due ?? 0), 0))} agreed.`)} <span class="wide">{t("Schichten lassen sich ziehen, oder mit Alt und den Pfeiltasten verschieben.", "Drag a shift, or move it with Alt and the arrow keys.")}</span></p>
  {:else}
    {#if mine.fault}<Fault fault={mine.fault} again={mine.again} />{:else if mine.value}<OwnShifts v={mine.value} again={mine.again} />{:else}<div class="wait tall"></div>{/if}
    {#if v.state === "out" || week}
      <section class="card">
        <div class="team"><h2 class="ct"><Icon name="team" />{v.team}, {weekOf(v.monday)}</h2>{@render weeks(v)}</div>
        {#if v.shifts.length}<WeekPlan plan={v} {me} /><div class="acts under"><button class="b" onclick={() => print()}><Icon name="files" size={13} />{t("Drucken", "Print")}</button></div>
        {:else}<p class="says">{v.says || t("Für diese Woche ist noch kein Plan draußen.", "No plan is out for this week yet.")}</p>{/if}
      </section>
    {/if}
  {/if}
</div>

{#snippet ahead(p: Plan)}
  {#if p.ahead?.length}
    <nav class="ahead" aria-label={t("Die nächsten Wochen", "The weeks to come")}>
      {#each p.ahead as w (w.monday)}<a href={link(w.monday)} class:tight={w.open > 0} aria-current={w.monday === p.monday ? "true" : undefined}><b>{shortDay(w.monday)}</b><small>{w.open ? t(`${w.open} offen`, `${w.open} open`) : w.state === "out" ? t("verschickt", "sent") : t("besetzt", "filled")}</small></a>{/each}
    </nav>
  {/if}
{/snippet}

{#snippet weeks(p: Plan)}
  <nav class="acts" aria-label={t("Woche", "Week")}>
    {#if p.monday > p.first}<a class="b round" href={link(add(p.monday, -7))} aria-label={t("Woche davor", "Week before")}><Icon name="back" size={14} /></a>{/if}
    {#if p.monday !== monday(today)}<a class="b" href={link(monday(today))}>{t("Diese Woche", "This week")}</a>{/if}
    {#if p.monday < p.last}<a class="b round" href={link(add(p.monday, 7))} aria-label={t("Woche danach", "Week after")}><Icon name="arrow" size={14} /></a>{/if}
  </nav>
{/snippet}

{#if v?.shifts.length}<PlanPaper plan={v} />{/if}
{#if v && picked}<ShiftSheet plan={v} shift={picked} onplan={plan.set} onclose={() => (picked = undefined)} />{/if}
{#if v && adding}<ShiftSheet plan={v} day={adding.day} person={adding.person} onplan={plan.set} onclose={() => (adding = undefined)} />{/if}
{#if person}<TimesSheet {person} times={person.cannot ?? []} onclose={() => (person = undefined)} ondone={plan.again} />{/if}
{#if needs && need.value}<NeedSheet needs={need.value} onclose={() => (needs = false)} ondone={() => (plan.again(), need.again())} />{/if}

<style>
  .ahead {
    display: flex;
    gap: 8px;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .ahead a {
    display: grid;
    flex: 1 0 5.5rem;
    padding: 10px 14px;
    border-radius: 14px;
    background: var(--surface);
    color: var(--t2);
  }
  .ahead b {
    font-weight: 500;
    color: var(--ink);
  }
  .ahead .tight small {
    color: var(--ink);
    font-weight: 600;
  }
  .ahead a[aria-current] {
    outline: 1.5px solid var(--ink);
    outline-offset: -1.5px;
  }
  .tall {
    height: 420px;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 8px;
  }
  .sel {
    background: var(--ink);
    color: var(--bg-page);
  }
  .first {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--s6, 32px);
    align-items: start;
  }
  .send {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 24px;
  }
  .send > div:first-child {
    flex: 1 1 20rem;
  }
  .send .says {
    margin-top: 4px;
  }
  .under {
    margin-top: 16px;
  }
  .end {
    margin-left: auto;
  }
  .sum {
    padding: 0 var(--s5);
  }
  .team {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 12px;
  }
  .team .ct {
    margin: 0;
  }
  @media (max-width: 47.5em) {
    .wide {
      display: none;
    }
  }
  @media (max-width: 53.75em) {
    .first {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
