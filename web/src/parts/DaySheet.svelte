<script lang="ts">
  // One day: from when to when, the break, and which projects it went into.
  // What the working time act says about it stands there while one types.
  import { tick } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type Day, type Stretch } from "../api.ts";
  import { add, clock, dayName, field, hours, longDay, minutes, monthName } from "../words.ts";
  import DayBar, { axis } from "./DayBar.svelte";
  let { day, person, hr = false, onclose, ondone }: { day: Day; person?: string; /** may change a month the payroll has */ hr?: boolean; onclose: () => void; ondone?: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const from = {
    work: day.proposed?.work ?? (day.work.length ? day.work : [{ from: 540, to: 720 }, { from: 750, to: 1050 }]),
    break: day.proposed?.break ?? day.break,
    lines: day.lines.length || !day.proposed ? day.lines.map((l) => ({ project: l.project, activity: l.activity ?? "", minutes: l.minutes, note: l.note ?? "", billed: !!l.invoice })) : day.proposed.lines.map((l) => ({ project: l.project, activity: "", minutes: l.minutes, note: l.note ?? "", billed: false })),
  };
  const shut = $derived(!!day.sent && !hr);
  const ends = (l: Stretch[]) => l.map((s) => ({ a: field(s.from), b: field(s.to) }));
  const started = from.lines.map((l) => ({ ...l, time: field(l.minutes) }));
  // svelte-ignore state_referenced_locally
  const f = $state({ work: ends(from.work), break: from.break, lines: started, note: day.note ?? "" });
  /** What was said about a project takes the place of what stood there for it. What somebody else entered stays, what was only suggested goes. */
  const book = (l: { project: string; minutes?: number }[]) => {
    const kept = started.filter((x) => x.billed || (day.lines.length && !l.some((y) => y.project === x.project)));
    let left = all - [...kept, ...l].reduce((a, x) => a + (x.minutes ?? 0), 0);
    return [...kept, ...l.map((x) => {
      const m = x.minutes || Math.max(0, left);
      if (!x.minutes) left = 0; // the rest of the day goes to one
      return { project: x.project, activity: "", minutes: m, note: "", billed: false, time: field(m) };
    })];
  };
  // svelte-ignore state_referenced_locally
  const said = new Said(f, reads("day", `${day.person}/${day.day}`), { fresh: false, show: { work: ends, lines: book } });
  const projects = data(() => api.listProjects({}), ["projects"]);
  const some = $derived((projects.value?.projects.find((p) => f.lines.some((l) => l.project === p.id)) ?? projects.value?.projects[0])?.name);
  const times = $derived(f.work.map((s) => ({ from: minutes(s.a), to: minutes(s.b) || (s.b === "00:00" ? 1440 : NaN) })).filter((s) => s.to > s.from).sort((a, b) => a.from - b.from));
  const all = $derived(times.reduce((a, s) => a + s.to - s.from, 0) - (f.break || 0));
  const gaps = $derived(times.slice(1).reduce((a, s, i) => a + Math.max(0, s.from - times[i]!.to), 0) + (f.break || 0));
  const must = $derived(all > 540 ? 45 : all > 360 ? 30 : 0);
  const booked = $derived(f.lines.reduce((a, l) => a + (minutes(l.time) || 0), 0));
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      const kept = await api.tellDay({ person, day: day.day, work: times, break: f.break || undefined, note: f.note.trim() || undefined, lines: f.lines.filter((l) => l.project && minutes(l.time)).map((l) => ({ project: l.project, activity: l.activity || undefined, minutes: minutes(l.time), note: l.note || undefined })) });
      const leave = kept?.findings.find((f) => /leave|on-sick|told-again/.test(f.code));
      if (kept) tell(leave ? leave.says : t("Der Tag zählt.", "The day counts."), { undo: true });
      ondone?.();
      onclose();
    }, true);
  const well = () =>
    doing.do(async () => {
      const s = await api.recovered({ person, last: add(day.day, -1) });
      if (s) tell([t("Eingetragen. Der Tag zählt wie jeder Arbeitstag.", "Entered. The day counts like any working day."), ...(s.says ?? [])].join(" "), { undo: true });
      ondone?.();
      onclose();
    }, true);
  const none = () => ((f.work = []), (f.lines = []));
</script>

<Sheet title={`${dayName(day.day)}, ${longDay(day.day)}`} {onclose}>
  <form id="day" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}><fieldset class="stack" disabled={shut}>
    {#if !shut}<Say {said} label={t("Wie war der Tag?", "How was the day?")} hint={t(`8 bis 17 Uhr mit 45 Minuten Pause${some ? `, davon 3 Stunden für ${some}` : ""}`, `8 to 17 with a break of 45 minutes${some ? `, 3 hours of it for ${some}` : ""}`)} />{/if}
    {#if day.sent}<p class="hint"><Icon name="info" size={15} />{shut ? t(`Der ${monthName(day.day)} ist schon beim Lohnbüro. Stimmt hier etwas nicht, sag es der Personalstelle. Sie ändert den Tag, und der Unterschied kommt mit dem nächsten Lohn.`, `The payroll office has ${monthName(day.day)} already. If something is not right here, tell who looks after people. They change the day, and the difference comes with the next pay.`) : t(`Der ${monthName(day.day)} ist schon beim Lohnbüro. Ändere den Tag trotzdem: Auf dem Zeitkonto zählt es sofort, und was den Lohn betrifft, geht mit dem nächsten Monat von selbst mit.`, `The payroll office has ${monthName(day.day)} already. Change the day anyway: it counts on the time account at once, and what matters for the pay goes along with the next month by itself.`)}</p>{/if}
    {#if day.byName}<p class="hint"><Icon name="write" size={15} />{day.was ? t(`${day.byName} hat diesen Tag geändert. Vorher stand hier ${day.was.work.length ? `${clock(day.was.work[0]!.from)} bis ${clock(day.was.work.at(-1)!.to)} Uhr, ${hours(day.was.minutes)}` : "nichts"}.`, `${day.byName} changed this day. Before, it said ${day.was.work.length ? `${clock(day.was.work[0]!.from)} to ${clock(day.was.work.at(-1)!.to)}, ${hours(day.was.minutes)}` : "nothing"}.`) : t(`${day.byName} hat diesen Tag eingetragen.`, `${day.byName} entered this day.`)}</p>{/if}
    <div class="sum"><span class="t-num">{hours(Math.max(0, all))}</span>{#if day.due}<span class="t2">{t(`von ${hours(day.due)}`, `of ${hours(day.due)}`)}</span>{/if}</div>
    <DayBar work={times} range={axis(times)} ticks label={times.length ? "" : t("Noch keine Zeiten", "No times yet")} />
    {#each f.work as s, i (i)}
      <div class="line">
        <label class="field"><span class:vh={i > 0}>{t("Von", "From")}</span><input type="time" bind:value={s.a} /></label>
        <label class="field"><span class:vh={i > 0}>{t("Bis", "To")}</span><input type="time" bind:value={s.b} /></label>
        <button type="button" class="b q round" aria-label={t("Diese Zeit weg", "Remove this time")} onclick={() => (f.work = f.work.filter((x) => x !== s))}><Icon name="x" size={13} /></button>
      </div>
    {/each}
    <div class="acts">
      <button type="button" class="b" onclick={() => (f.work = [...f.work, { a: f.work.at(-1)?.b ?? "13:00", b: field(Math.min(1439, (minutes(f.work.at(-1)?.b ?? "13:00") || 780) + 120)) }])}><Icon name="plus" size={13} />{t("Noch eine Zeit", "Another time")}</button>
      {#if f.work.length}<button type="button" class="b q" onclick={none}>{t("Gar nicht gearbeitet", "Did not work at all")}</button>{/if}
      {#if f.work.length === 1}<label class="pause"><span>{t("Pause", "Break")}</span><input class="in" type="number" min="0" max="240" step="5" bind:value={f.break} /><span>{t("Minuten", "minutes")}</span></label>{/if}
    </div>
    {#each day.findings.filter((f) => ["rest-short", "on-leave", "on-sick"].includes(f.code)) as f (f.code)}<p class="hint"><Icon name="info" size={15} />{f.says}</p>{/each}
    {#if day.findings.some((f) => f.code === "on-sick")}<button type="button" class="b fit" disabled={doing.now} onclick={well}>{t(`Krank nur bis ${longDay(add(day.day, -1))}`, `Sick only until ${longDay(add(day.day, -1))}`)}</button>{/if}

    {#if projects.value?.projects.length}
      <h3>{t("Wofür?", "What for?")}{#if booked}<small>{t(`${hours(booked)} auf Projekten`, `${hours(booked)} on projects`)}</small>{/if}</h3>
      {#each f.lines as l, i (i)}
        {@const p = projects.value.projects.find((x) => x.id === l.project)}
        <div class="book">
          <select class="in" bind:value={l.project} disabled={l.billed} aria-label={t("Projekt", "Project")}>
            {#each projects.value.projects as x (x.id)}<option value={x.id}>{x.name}{x.customer ? `, ${x.customer}` : ""}</option>{/each}
          </select>
          <input class="in" type="time" bind:value={l.time} disabled={l.billed} aria-label={t("Wie lange", "How long")} />
          <button type="button" class="b q round" disabled={l.billed} aria-label={t("Zeile weg", "Remove the line")} onclick={() => (f.lines = f.lines.filter((x) => x !== l))}><Icon name="x" size={13} /></button>
          {#if p?.activities.length}
            <select class="in act" bind:value={l.activity} disabled={l.billed} aria-label={t("Tätigkeit", "Activity")}><option value="">{t("Tätigkeit offen", "No activity")}</option>{#each p.activities as a (a.id)}<option value={a.id}>{a.name}</option>{/each}</select>
          {/if}
          <input class="in what" bind:value={l.note} disabled={l.billed} placeholder={t("Was genau?", "What exactly?")} aria-label={t("Was genau?", "What exactly?")} />
          {#if l.billed}<small class="full">{t("Steht schon auf einer Rechnung und bleibt deshalb so.", "Already on an invoice, so it stays.")}</small>{/if}
        </div>
      {/each}
      <button type="button" class="b fit" onclick={async (e) => {
        const at = e.currentTarget;
        f.lines = [...f.lines, { project: projects.value!.projects[0]!.id, activity: "", minutes: 0, note: "", billed: false, time: field(Math.max(0, all - booked) || 60) }];
        // On with the new one, for a keyboard and for who only listens.
        await tick();
        at.previousElementSibling?.querySelector("select")?.focus();
      }}><Icon name="plus" size={13} />{t("Zeit auf ein Projekt buchen", "Book time on a project")}</button>
    {/if}
    <label class="field"><span>{t("Notiz", "Note")}</span><input bind:value={f.note} /></label>
    <div class="tells" aria-live="polite">
      {#if must && gaps < must}<p class="hint"><Icon name="info" size={15} />{t(`Bei dieser Länge gehören ${must} Minuten Pause dazu, hier sind es ${gaps}.`, `A day this long needs ${must} minutes of break, here it is ${gaps}.`)}</p>{/if}
      {#if all > 600}<p class="hint"><Icon name="info" size={15} />{t("Mehr als zehn Stunden am Tag sind nicht erlaubt. Trag trotzdem ein, was war.", "More than ten hours a day are not allowed. Enter what it was anyway.")}</p>{/if}
      {#if day.away === "leave" && !day.halfAway && all > 0 && !day.work.length}<p class="hint"><Icon name="sun" size={15} />{person ? t("Für diesen Tag steht Urlaub. Trägst du hier Arbeit ein, kommt der Urlaubstag zurück.", "This day is entered as leave. If you enter work here, the day of leave comes back.") : t("Für diesen Tag steht Urlaub. Trag ruhig ein, was war. Ich frage dann gleich, ob du den Urlaubstag zurückbekommst.", "This day is entered as leave. Do enter how it was. I then ask at once whether you get the day of leave back.")}</p>{/if}
      {#if booked > Math.max(0, all)}<p class="hint"><Icon name="info" size={15} />{t(`Auf Projekten steht mehr als der Tag hatte (${clock(Math.max(0, all))}).`, `There is more on projects than the day had (${clock(Math.max(0, all))}).`)}</p>{/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  </fieldset></form>
  {#snippet foot()}
    {#if shut}<button class="b p l" onclick={onclose}>{t("Alles klar", "All right")}</button>
    {:else}<button class="b p l" form="day" disabled={doing.now}>{t("Tag so eintragen", "Enter the day like this")}</button>
      <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}
  {/snippet}
</Sheet>

<style>
  fieldset {
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .sum {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .line {
    display: grid;
    grid-template-columns: 1fr 1fr auto;
    gap: 8px;
    align-items: end;
  }
  .line .b {
    height: 40px;
  }
  .pause {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    margin-left: auto;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .pause input {
    width: 4.75rem;
    min-height: 32px;
    padding: 4px 10px;
  }
  .hint {
    display: flex;
    gap: 10px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  .hint :global(svg) {
    margin-top: 2px;
  }
  h3 {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    margin-top: 8px;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  .book {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 6.5rem 32px;
    gap: 6px 8px;
    align-items: center;
  }
  .act,
  .what,
  .full {
    grid-column: 1 / -1;
  }
  .act + .what {
    margin-top: 0;
  }
  .fit {
    justify-self: start;
  }
</style>
