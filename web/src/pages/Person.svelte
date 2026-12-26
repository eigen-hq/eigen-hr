<script lang="ts">
  // One person's file: what is to do for them, what they agreed to, their
  // time off, their papers. They see their own, their lead a part of it.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, day, daysTo, Doing, fileURL, first, go, list, money, t, tell, titled, upload, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Log from "@cell/app/Log.svelte";
  import Menu, { type Item } from "@cell/app/Menu.svelte";
  import { openAccount, type Handover } from "../account.ts";
  import { api, type Absence, type File as Folder, type FreeDay, type Paper, type Step } from "../api.ts";
  import AccidentCard from "../parts/accident/AccidentCard.svelte";
  import AccidentSheet from "../parts/accident/AccidentSheet.svelte";
  import AccountSheet from "../parts/AccountSheet.svelte";
  import BackSheet from "../parts/BackSheet.svelte";
  import Beads from "../parts/Beads.svelte";
  import EditSheet from "../parts/EditSheet.svelte";
  import Family, { type Sheets } from "../parts/family/Family.svelte";
  import EndSheet from "../parts/EndSheet.svelte";
  import LeaveSheet from "../parts/LeaveSheet.svelte";
  import LeftSheet from "../parts/LeftSheet.svelte";
  import ForgetSheet from "../parts/ForgetSheet.svelte";
  import LooksSheet from "../parts/LooksSheet.svelte";
  import PaperGone from "../parts/PaperGone.svelte";
  import House from "../parts/House.svelte";
  import MySlips from "../parts/MySlips.svelte";
  import NextLeadSheet from "../parts/NextLeadSheet.svelte";
  import PaperSheet from "../parts/PaperSheet.svelte";
  import SevereSheet from "../parts/SevereSheet.svelte";
  import ProofCard from "../parts/ProofCard.svelte";
  import SickSheet from "../parts/SickSheet.svelte";
  import TalkCard from "../parts/TalkCard.svelte";
  import TermsSheet from "../parts/TermsSheet.svelte";
  import TakeSheet from "../parts/TakeSheet.svelte";
  import Wanted from "../parts/Wanted.svelte";
  import { contracts, days, hours, howLong, kind, longDay, missing, off, papers, part, span, week, weekLetters } from "../words.ts";
  let { me }: { me: Me } = $props();
  // svelte-ignore state_referenced_locally
  const own = part(0) === "me", id = own || part(1) === "me" ? String(me.more.id) : part(1);
  const view = $derived(part(own ? 1 : 2) || undefined);
  let whole = $state(false);
  const file = data(() => api.getPerson({ person: id }), ["people", "terms", "payfacts", "absences", "papers", "steps", "settings"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  // Of a colleague there is no file to see, but who they are and how to reach them.
  const mate = $derived(file.fault?.code === "not-yours");
  $effect(() => void (mate && go("/people?who=" + id, true)));
  const f = $derived(file.value);
  const p = $derived(f?.person);
  titled(() => p?.name);
  const mine = $derived(id === me.more.id), hr = $derived(!!me.more.hr), lacks = $derived(f?.missing ?? []);
  const lead = $derived(staff.value?.people.find((x) => x.id === p?.lead));
  const now = $derived(f?.terms.findLast((x) => daysTo(x.since) <= 0) ?? f?.terms[0]);
  const later = $derived(f?.terms.filter((x) => x !== now && daysTo(x.since) > 0) ?? []);
  const past = $derived(f?.terms.filter((x) => x !== now && daysTo(x.since) <= 0).reverse() ?? []);
  type What = "edit" | "left" | "facts" | "terms" | "end" | "leave" | "sick" | "paper" | "severe" | "take" | "hurt" | "forget" | "looks" | "team";
  let given = $state.raw<Handover>(), big = $state<Sheets>();
  // svelte-ignore state_referenced_locally
  let sheet = $state<What | undefined>(view === "pay" ? "facts" : (view === "terms" || view === "team") && hr ? view : undefined);
  const close = () => {
    sheet = undefined;
    if (view) void go(mine ? "/me" : `/people/${id}`, true);
  };
  const doing = new Doing();
  const tick = (s: Step) => doing.do(async () => (await api.tickStep({ id: s.id, undo: !!s.done || undefined }), file.again()));
  /** What was to change stays as it is today. */
  const stay = (c: NonNullable<Folder["coming"]>[number]) => {
    const today = { ...p, insurer: f!.payFacts?.insurer } as Record<string, unknown>, change = Object.fromEntries(Object.keys(c.change).map((k) => [k, today[k] ?? ""]));
    return doing.do(async () => (await api.changePerson({ id, from: c.day, ...change }), tell(t("Dann bleibt es, wie es ist.", "Then it stays as it is."), { undo: true }), file.again()), true);
  };
  const whose = (s: Step) => (s.who === "app" ? t("mache ich", "I do it") : s.who === "it" ? "IT" : s.who === "lead" ? (lead ? first(lead.name) : t("Leitung", "Lead")) : s.who === "person" ? (p ? first(p.name) : "") : t("Personal", "HR"));
  // The end of a fixed term is known from the first day on: only a plan for leaving says that they go.
  const leaves = $derived(f?.stage === "left" || !!f?.steps.some((s) => s.plan === "out"));
  const plan = $derived(f?.steps.filter((s) => s.plan === (leaves ? "out" : "in")) ?? []);
  const doneAll = $derived(plan.length > 0 && plan.every((s) => s.done));
  type Run = (fn: () => Promise<unknown>, says: string) => { label: string; press: () => unknown };
  const payroll = (run: Run) => run(async () => (await api.tellPayroll({ person: id }), tell(t("Die Mail ans Lohnbüro ist unterwegs.", "The mail to the payroll office is on its way."))), t("Dem Lohnbüro schicken", "Send to the payroll office"));
  /** What the next file is, when a step asked for it. */
  let as = "other", box = $state<HTMLInputElement>();
  const act = (s: Step) => {
    if (s.done || !p) return;
    const out = s.key === "contract" && s.since ? f?.papers.find((x) => x.kind === "contract" && x.state === "sent") : undefined;
    if (out) return { label: t("Ansehen", "Have a look"), press: () => go("/papers/" + out.id) };
    const run: Run = (fn, says) => ({ label: says, press: () => doing.do(async () => (await fn(), file.again())) });
    const known: Record<string, () => { label: string; press: () => unknown }> = {
      "in/contract": () => run(async () => go("/papers/" + (await api.draftContract({ person: id })).id), t("Entwurf ansehen", "See the draft")),
      "in/account": () => run(async () => (given = await openAccount(id, p!.name)), t("Konto anlegen", "Create it")),
      "out/account": () => run(async () => (await api.closeAccount({ person: id }), tell(t("Das Konto schließt am letzten Tag von selbst.", "The account closes by itself on the last day."))), t("Zum letzten Tag schließen", "Close on the last day")),
      "out/reference": () => run(async () => go("/papers/" + (await api.draftReference({ person: id })).id), t("Entwurf machen", "Draft it")),
      "in/payroll": () => payroll(run),
      "out/payroll": () => payroll(run),
      "out/notice": () => ({ label: t("Ablegen", "File it"), press: () => ((as = "notice"), box?.click()) }),
      "out/leave": () => ({ label: t("Freie Tage eintragen", "Enter time off"), press: () => (sheet = "leave") }),
      "out/team": () => ({ label: t("Festlegen", "Settle it"), press: () => (sheet = "team") }),
      "in/facts": () => ({ label: t("Eintragen", "Enter it"), press: () => (sheet = "facts") }),
    };
    const k = `${s.plan}/${s.key}`;
    return hr || s.yours ? known[k]?.() : undefined;
  };
  const account = $derived(f?.steps.find((s) => s.plan === "in" && s.key === "account"));
  const gone = $derived(f?.stage === "left");
  const items = $derived<Item[]>([
    ...((hr || mine) && !gone ? [{ label: t("Familie und Stunden", "Family and hours"), press: () => (big = "pick"), hint: t("Kind, Elternzeit, Pflege, andere Stunden", "Child, parental leave, care, other hours") }] : []),
    ...(hr || mine ? [{ label: mine ? t("Meine Daten mitnehmen", "Take my data along") : t("Alle Daten mitgeben", "Hand over all data"), press: () => (sheet = "take") }] : []),
    ...(mine ? [{ label: t("Wer meine Akte geöffnet hat", "Who opened my file"), press: () => (sheet = "looks") }] : []),
    ...(!mine && !gone ? [{ label: t("Unfall aufschreiben", "Write down an accident"), press: () => (sheet = "hurt") }] : []),
    ...(!mine && gone ? [{ label: t("Arbeitszeit ansehen", "See working time"), press: () => go("/time?person=" + id) }] : []),
    ...(hr && !mine && !gone ? [{ label: t("Schwerbehinderung eintragen", "Enter a severe disability"), press: () => (sheet = "severe"), hint: t("Nur wenn es dir gesagt wurde", "Only when you were told") }] : []),
    ...(hr && !leaves && account?.done && daysTo(p?.start ?? "") > -60 ? [{ label: t("Noch einmal einladen", "Invite again"), press: () => doing.do(async () => (given = await openAccount(id, p!.name))), hint: t("Wenn die Einladung nicht ankam", "If the invitation did not arrive") }] : []),
    ...(hr && !mine && (gone || (f?.stage === "coming" && !p?.username && !f.papers.some((x) => x.kind === "contract" && x.state === "agreed"))) ? (["-", { label: gone ? t("Auf Wunsch löschen", "Delete on request") : t("Eintrag löschen", "Delete the entry"), bad: true, press: () => (sheet = "forget"), hint: gone ? t("Was weg darf und was noch bleiben muss", "What may go and what has to stay") : t("Wenn doch nichts daraus wird", "If nothing comes of it") }] as Item[]) : []),
  ]);
  let away = $state<Paper>();
  /** Agreed time off holds: whoever needs somebody after all asks them. */
  let wants = $state.raw<{ a: Absence; holidays: FreeDay[] }>();
  const askable = (a: Absence) => !mine && a.state === "yes" && !a.closing && !a.wanted && !!a.last && daysTo(a.last) >= 0 && ["leave", "comp", "special", "unpaid", "training", "education"].includes(a.kind);
  const wish = (a: Absence) => doing.do(async () => void (wants = { a, holidays: (await api.listAway({ from: a.first, to: a.last! })).holidays ?? [] }));
  const stateOf = (x: Paper) => (x.state === "agreed" ? (x.kind === "contract" || x.kind === "change" ? t("gilt", "holds") : "") : x.state === "sent" ? t("unterwegs", "sent") : x.state === "withdrawn" ? t("zurückgezogen", "taken back") : t("Entwurf", "draft"));
  const since = $derived(p?.start ? (daysTo(p.start) > 0 ? t(`Fängt am ${longDay(p.start)} an`, `Starts on ${longDay(p.start)}`) : t(`Seit ${longDay(p.start)} hier`, `Here since ${longDay(p.start)}`)) : t("Noch ohne ersten Tag", "No first day yet"));
  const word = (k: string) => t(missing[k]?.de ?? k, missing[k]?.en ?? k);
  async function add(e: Event) {
    const box = e.currentTarget as HTMLInputElement, x = box.files?.[0];
    if (!x) return;
    await doing.do(async () => {
      const up = await upload(x);
      await api.keepPaper({ person: id, title: x.name.replace(/\.\w+$/, ""), kind: as, file: up.id });
      as = "other";
      tell(t("Abgelegt.", "Filed."), { undo: true });
      file.again();
    });
    box.value = "";
  }
</script>

<div class="page">
  {#if file.fault && !mate}<Lost fault={file.fault} again={file.again} to="/people" all={t("Zu den Menschen", "To the people")} />
  {:else if !f || !p}<div class="wait top"></div><div class="two"><div class="wait tall"></div><div class="wait tall"></div></div>
  {:else}
    <header class="head me">
      <Avatar name={p.name} size={84} />
      <div class="mid">
        <p class="eyebrow">{[p.title, p.team].filter(Boolean).join(", ")}</p>
        <h1 class="headline">{p.name}</h1>
        <p class="lead">{since}{#if p.end}{t(`, letzter Tag ${longDay(p.end)}`, `, last day ${longDay(p.end)}`)}{:else if lead}{t(`, geführt von ${lead.name}`, `, led by ${lead.name}`)}{/if}.</p>
      </div>
      <div class="acts">
        {#if !mine && !gone}
          <button class="b l" onclick={() => (sheet = "leave")}><Icon name="sun" size={14} />{t("Freie Tage", "Time off")}</button>
          <button class="b l" onclick={() => (sheet = "sick")}><Icon name="moon" size={14} />{t("Krank melden", "Report ill")}</button>
          <a class="b l" href="/time?person={id}"><Icon name="clock" size={14} />{t("Arbeitszeit", "Working time")}</a>
        {/if}
        {#if !mine && (p.mail || p.ownMail)}<a class="b l" href="mailto:{p.mail || p.ownMail}"><Icon name="mail" size={14} />{t("Schreiben", "Write")}</a>{/if}
        {#if items.length}<Menu {items} label={t("Mehr", "More")} class="b l round"><Icon name="dots" size={16} /></Menu>{/if}
      </div>
    </header>

    {#if lacks.length && (hr || mine) && f.stage !== "left"}
      <section class="card need miss">
        <div><p class="t-title">{mine && !hr ? t("Für dein Gehalt fehlt noch etwas", "Your pay still needs something") : t("Hier fehlt noch etwas", "Something is missing here")}</p><p class="says">{t(`Für Vertrag und Lohn: ${list(lacks.map(word))}.`, `For contract and payroll: ${list(lacks.map(word))}.`)}</p></div>
        <div class="acts">
          <button class="b p l" onclick={() => (sheet = lacks.some((m) => ["terms", "pay"].includes(m)) && hr ? "terms" : lacks.some((m) => ["iban", "taxId", "socialNo", "insurer"].includes(m)) && !lacks.some((m) => ["address", "born", "title", "start"].includes(m)) ? "facts" : "edit")}>{t("Eintragen", "Enter it")}</button>
        </div>
      </section>
    {/if}

    {#if plan.length && !doneAll}
      <section class="card">
        <h2 class="ct"><Icon name="todo" />{leaves ? t("Bis zum Abschied", "Until the farewell") : t("Bis zum Ankommen", "Until they have settled in")}<span class="end">{t(`${plan.filter((s) => s.done).length} von ${plan.length}`, `${plan.filter((s) => s.done).length} of ${plan.length}`)}</span></h2>
        {#if f.leadAway}<p class="says ahead">{f.leadAway}</p>{/if}
        <ol class="road">
          {#each plan as s (s.id)}
            {@const a = act(s)}
            {@const own = hr || s.yours}
            <li class:done={s.done} class:late={s.state === "late"}>
              {#if s.who === "app" || !own}<span class="dot">{#if s.done}<Icon name="check" size={12} />{:else if s.who === "app"}<Icon name="ai" size={12} />{/if}</span>
              {:else}<button class="dot" aria-label={s.done ? t(`${s.title}: doch nicht erledigt`, `${s.title}: not done after all`) : t(`${s.title}: erledigt`, `${s.title}: done`)} aria-pressed={!!s.done} disabled={doing.now} onclick={() => tick(s)}>{#if s.done}<Icon name="check" size={12} />{/if}</button>{/if}
              <span class="mid"><b>{s.title}</b><small>{s.done ? `${day(s.done)}${s.said ? `, ${s.said}` : ""}` : [s.said === "again" ? t("Noch einmal melden, es hat sich etwas geändert", "Tell them again, something has changed") : s.said === "asked" ? t("Die IT ist gebeten", "IT is asked") : s.state === "sent" ? t(`seit ${longDay(s.since!)}`, `since ${longDay(s.since!)}`) : whose(s), s.due && (s.state === "late" ? t(`seit ${longDay(s.due)} dran`, `due since ${longDay(s.due)}`) : t(`bis ${longDay(s.due)}`, `by ${longDay(s.due)}`))].filter(Boolean).join(", ")}</small></span>
              {#if a}<button class="b" disabled={doing.now} onclick={() => void a.press()}>{a.label}</button>{/if}
            </li>
          {/each}
        </ol>
      </section>
    {/if}

    {#if f.stage !== "left"}<Family person={mine ? undefined : id} name={mine ? "" : p.name} may={hr || mine} plan={hr ? f.steps : []} bind:open={big} ondone={file.again} />{/if}

    <div class="two">
      <div>
        <section class="card">
          <h2 class="ct"><Icon name="files" />{t("Das ist vereinbart", "What is agreed")}{#if hr}<span class="end pa">{#if !leaves}<button class="lk" onclick={() => (sheet = "end")}>{t("Verlässt uns", "Is leaving")}</button>{/if}<button class="lk" onclick={() => (sheet = "terms")}>{t("Ändern", "Change")}</button></span>{:else if mine && !gone}<button class="lk end" onclick={() => (big = "hours")}>{t("Andere Stunden wünschen", "Ask for other hours")}</button>{/if}</h2>
          {#if now}
            <p class="t-title">{contracts[now.kind] ? t(contracts[now.kind]!.de, contracts[now.kind]!.en) : ""}{now.until ? t(` bis ${longDay(now.until)}`, ` until ${longDay(now.until)}`) : ""}, {hours(now.week.reduce((a, x) => a + x, 0)).replace(":00", "")} {t("in der Woche", "a week")}</p>
            <div class="wk" aria-hidden="true">{#each week as d, i (d)}<span><i class:none={!now.week[d]} style:height="{(now.week[d]! / Math.max(...now.week, 1)) * 100}%" style:--i={i}></i><small>{weekLetters[i]}</small></span>{/each}</div>
            <dl class="kv">
              {#if now.pay}<dt>{now.payPer === "hour" ? t("Lohn je Stunde", "Pay an hour") : t("Gehalt im Monat", "Pay a month")}</dt><dd>{money(now.pay)}</dd>{/if}
              {#if now.leave}<dt>{t("Urlaub im Jahr", "Leave a year")}</dt><dd>{days(now.leave)}</dd>{/if}
              <dt>{t("Kündigungsfrist", "Notice")}</dt><dd>{now.notice ? t(`${now.notice} Monate zum Monatsende`, `${now.notice} months to the end of a month`) : t("wie im Gesetz", "as the law says")}</dd>
              {#if now.trialTo && daysTo(now.trialTo) >= 0}<dt>{t("Probezeit bis", "Trial until")}</dt><dd>{longDay(now.trialTo)}</dd>{/if}
            </dl>
            {#each later as x (x.id)}<p class="says small chg"><Icon name="arrow" size={13} />{t(`Ab ${longDay(x.since)}: ${hours(x.week.reduce((a, y) => a + y, 0)).replace(":00", "")} in der Woche`, `From ${longDay(x.since)}: ${hours(x.week.reduce((a, y) => a + y, 0)).replace(":00", "")} a week`)}{x.pay ? `, ${money(x.pay)}` : ""}{x.why ? `. ${x.why}` : ""}</p>{/each}
            {#if past.length}<details><summary>{t("Was vorher galt", "What held before")}</summary>{#each past as x (x.id)}<p class="says small">{t(`Ab ${longDay(x.since)}`, `From ${longDay(x.since)}`)}: {hours(x.week.reduce((a, y) => a + y, 0)).replace(":00", "")} {t("in der Woche", "a week")}{x.pay ? `, ${money(x.pay)}` : ""}{x.why ? `. ${x.why}` : ""}</p>{/each}</details>{/if}
          {:else}<p class="mute">{t("Stunden und Gehalt stehen noch nicht fest.", "Hours and pay are not settled yet.")}</p>{/if}
        </section>
        {#if hr || mine || f.papers.length}<section class="card">
          <h2 class="ct"><Icon name="bk" />{t("Dokumente", "Papers")}{#if hr}<span class="end pa"><label class="lk">{t("Ablegen", "File one")}<input type="file" class="vh" bind:this={box} onchange={add} /></label><button class="lk" onclick={() => (sheet = "paper")}>{t("Schreiben", "Write one")}</button></span>{/if}</h2>
          <div class="rows">
            {#each f.papers as x (x.id)}
              {#if x.file}<div class="fi"><a class="row" href={fileURL(+x.file)} target="_blank" rel="noreferrer"><Icon name="files" size={16} /><span class="mid"><b class="cut">{x.title}</b><small>{t(papers[x.kind]?.de ?? "", papers[x.kind]?.en ?? "")}, {day(x.made)}</small></span><Icon name="open" size={14} /></a>{#if hr && x.kind !== "contract" && x.kind !== "change"}<button class="b q round" aria-label={t(`${x.title} löschen`, `Delete ${x.title}`)} title={t("Löschen", "Delete")} onclick={() => (away = x)}><Icon name="x" size={13} /></button>{/if}</div>
              {:else}<a class="row" href="/papers/{x.id}"><Icon name={x.state === "draft" ? "write" : x.kind === "letter" ? "mail" : "files"} size={16} /><span class="mid"><b class="cut">{x.title}</b><small>{t(papers[x.kind]?.de ?? "", papers[x.kind]?.en ?? "")}, {day(x.agreed || x.sent || x.made)}</small></span>{#if stateOf(x)}<span class="tag">{stateOf(x)}</span>{/if}</a>{/if}
            {:else}<p class="mute pad">{t("Noch nichts abgelegt.", "Nothing filed yet.")}</p>{/each}
          </div>
          {#if (hr || mine) && p.start}<Wanted {me} {id} name={p.name} {leaves} />{/if}
        </section>{/if}
        {#if hr || mine}<ProofCard {me} {id} name={p.name} {gone} />{/if}
        <AccidentCard {id} />
      </div>
      <div>
        <section class="card">
          <h2 class="ct"><Icon name="sun" />{t(`Urlaub ${f.leave.year}`, `Leave in ${f.leave.year}`)}<span class="end">{gone ? "" : f.leave.unsure ? t("Rest noch offen", "rest not known yet") : `${days(Math.max(0, f.leave.free))} ${t("übrig", "left")}`}</span></h2>
          {#if !gone}<Beads y={f.leave} />{/if}
          {#if !gone}<p class="small open"><a class="lk" href="/time?{new URLSearchParams({ ...(mine ? {} : { person: id }), account: "1" })}">{t("Zeitkonto ansehen", "See the time account")}</a></p>{/if}
          {#if f.leave.extra}<p class="says small open">{t(`${days(f.leave.extra)} davon gibt es wegen einer Schwerbehinderung.`, `${days(f.leave.extra)} of these are for a severe disability.`)}</p>{/if}
          {#if f.leave.says && !gone}<p class="says small open">{f.leave.says}</p>{/if}
          {#if f.leave.unsure && !gone}<p class="says small open">{t("Was vor dieser App schon genommen war, hat noch niemand eingetragen.", "Nobody has entered yet what was taken before this app.")}</p>{#if hr}<div class="acts"><button class="b l" onclick={() => (sheet = "left")}>{t("Resturlaub eintragen", "Enter leave left")}</button></div>{/if}{/if}
          {#if f.absences.length}
            <ul class="abs">{#each whole ? f.absences : f.absences.slice(0, 5) as a (a.id)}<li><span>{#if a.course?.file}<a class="lk" href={fileURL(+a.course.file)} target="_blank" rel="noreferrer" title={t("Anerkennung ansehen", "See the recognition")}>{off(a)}</a>{:else}{off(a)}{/if}</span><span class="t2">{a.last ? span(a.first, a.last) : t(`seit ${longDay(a.first)}`, `since ${longDay(a.first)}`)}</span><small>{a.state === "asked" ? t("angefragt", "asked for") : a.state === "no" ? t("abgesagt", "turned down") : a.wanted ? t("gefragt", "asked") : howLong(a)}{#if askable(a)}<button class="b q round" title={t("Um Tage bitten", "Ask for days back")} aria-label={t(`${span(a.first, a.last)}: um Tage bitten`, `${span(a.first, a.last)}: ask for days back`)} disabled={doing.now} onclick={() => wish(a)}><Icon name="chat" size={14} /></button>{/if}</small></li>{/each}</ul>
            {#if f.absences.length > 5 && !whole}<div><button class="lk" onclick={() => (whole = true)}>{t(`Alle ${f.absences.length} zeigen`, `Show all ${f.absences.length}`)}</button></div>{/if}
          {/if}
        </section>
        {#if f.stage !== "left" && (hr || mine || p.lead === me.more.id)}<TalkCard {me} {id} />{/if}
        {#if !hr && !mine}<ProofCard {me} {id} name={p.name} {gone} />{/if}
        {#if hr || mine}
          <MySlips {id} />
          <section class="card">
            <h2 class="ct"><Icon name="user" />{t("Angaben", "Details")}<button class="lk end" onclick={() => (sheet = "edit")}>{t("Ändern", "Change")}</button></h2>
            <dl class="kv">
              {#if p.mail}<dt>{t("Bei der Arbeit", "At work")}</dt><dd>{p.mail}</dd>{/if}
              {#if p.ownMail}<dt>{t("Privat", "Private")}</dt><dd>{p.ownMail}</dd>{/if}
              {#if p.phone}<dt>{t("Telefon", "Phone")}</dt><dd>{p.phone}</dd>{/if}
              {#if p.street || p.town}<dt>{t("Anschrift", "Address")}</dt><dd>{[p.street, p.town].filter(Boolean).join(", ")}</dd>{/if}
              {#if p.born}<dt>{t("Geboren", "Born")}</dt><dd>{longDay(p.born)}</dd>{/if}
              {#if p.number}<dt>{t("Personalnummer", "Staff number")}</dt><dd>{p.number}</dd>{/if}
            </dl>
            {#if f.coming?.length}<ul class="soon">{#each f.coming as c (c.day)}<li><span>{c.says}</span><button class="lk" disabled={doing.now} aria-label={t(`Doch nicht: ${c.says}`, `Call it off: ${c.says}`)} onclick={() => stay(c)}>{t("Doch nicht ändern", "Do not change it")}</button></li>{/each}</ul>{/if}
            {#if f.payFacts}
              <h3>{t("Für den Lohn", "For the payroll")}<button class="lk" onclick={() => (sheet = "facts")}>{t("Ändern", "Change")}</button></h3>
              <dl class="kv">
                <dt>{t("Bankverbindung", "Bank account")}</dt><dd>{f.payFacts.iban ? `${f.payFacts.iban.slice(0, 4)} … ${f.payFacts.iban.slice(-4)}` : t("fehlt", "missing")}</dd>
                <dt>{t("Steuernummer", "Tax number")}</dt><dd>{f.payFacts.taxId ? `… ${f.payFacts.taxId.slice(-4)}` : t("fehlt", "missing")}</dd>
                <dt>{t("Sozialversicherung", "Social security")}</dt><dd>{f.payFacts.socialNo ? `… ${f.payFacts.socialNo.slice(-4)}` : t("fehlt", "missing")}</dd>
                <dt>{t("Krankenkasse", "Health insurance")}</dt><dd>{f.payFacts.insurer || t("fehlt", "missing")}</dd>
              </dl>
            {/if}
          </section>
        {/if}
        {#if mine && !hr}<House {me} />{/if}
      </div>
    </div>
    {#if f.hidden}<p class="says small">{f.hidden}</p>{/if}
    {#if hr}<details class="card"><summary>{t("Was in dieser Akte passiert ist", "What happened in this file")}</summary>{#if !mine}<p class="acts lk0"><button class="b" onclick={() => (sheet = "looks")}>{t("Wer hineingesehen hat", "Who looked in")}</button></p>{/if}<div class="lg"><Log ref="person/{id}" limit={20} tables={["people", "terms", "absences", "papers", "proofs", "things"]} /></div></details>{/if}
  {/if}
</div>

{#if f && p}
  {#if wants}<BackSheet {...wants} asks={first(p.name)} onclose={() => (wants = undefined)} ondone={file.again} />{/if}
  {#if away}<PaperGone paper={away} onclose={() => (away = undefined)} ondone={file.again} />{/if}
  {#if given}<AccountSheet a={given} step={account?.done ? undefined : account?.id} onclose={() => (given = undefined)} ondone={file.again} />{/if}
  {#if sheet === "edit" || sheet === "facts"}<EditSheet file={f} {hr} {mine} pay={sheet === "facts"} people={staff.value?.people ?? []} onclose={close} ondone={file.again} />
  {:else if sheet === "terms"}<TermsSheet file={f} onclose={close} ondone={file.again} />
  {:else if sheet === "end"}<EndSheet {id} name={p.name} onclose={close} ondone={file.again} />
  {:else if sheet === "team" && p.end}<NextLeadSheet file={f} people={staff.value?.people ?? []} onclose={close} ondone={file.again} />
  {:else if sheet === "left"}<LeftSheet only={{ id, name: p.name, days: f.leave.days }} onclose={() => (close(), file.again())} />
  {:else if sheet === "leave"}<LeaveSheet person={id} me={id} name={p.name} onclose={close} ondone={file.again} />
  {:else if sheet === "hurt"}<AccidentSheet person={id} name={p.name} onclose={close} />
  {:else if sheet === "sick"}<SickSheet person={id} name={p.name} hr={!!me.more.hr} onclose={close} ondone={file.again} />
  {:else if sheet === "take"}<TakeSheet {id} {mine} left={f.stage === "left"} onclose={close} />
  {:else if sheet === "looks"}<LooksSheet {id} name={mine ? "" : p.name} onclose={close} />
  {:else if sheet === "forget"}<ForgetSheet person={id} onclose={close} ondone={(stays) => (stays ? file.again() : go("/people"))} />
  {:else if sheet === "paper"}<PaperSheet person={id} name={p.name} onclose={close} />
  {:else if sheet === "severe"}<SevereSheet person={id} name={p.name} now={f.severe} onclose={close} ondone={file.again} />{/if}
{/if}

<style>
  .soon {
    display: grid;
    gap: 6px;
    margin-top: 12px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .soon li {
    display: flex;
    gap: 12px;
    align-items: baseline;
    justify-content: space-between;
  }
  .soon button {
    flex: none;
  }
  .fi {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .fi .row {
    flex: 1;
    min-width: 0;
  }
  .lk0 {
    margin: 12px 0;
  }
  .open {
    margin: 14px 0 12px;
  }
  .top {
    height: 140px;
  }
  .tall {
    height: 260px;
  }
  .me {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 20px 28px;
  }
  .me .mid {
    display: grid;
    flex: 1 1 20rem;
    gap: 6px;
  }
  /* On a phone the face and what one can do share a line, the name has its own. */
  @media (max-width: 45em) {
    .me {
      justify-content: space-between;
    }
    .me .mid {
      order: 1;
      flex-basis: 100%;
    }
  }
  .miss {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 14px 24px;
  }
  .miss > div:first-child {
    flex: 1 1 20rem;
  }
  .ahead {
    margin-bottom: 12px;
  }
  .road li {
    position: relative;
    display: flex;
    align-items: center;
    gap: 16px;
    min-height: 54px;
  }
  .road li:not(:last-child)::after {
    content: "";
    position: absolute;
    left: 12px;
    top: 40px;
    bottom: -14px;
    width: 2px;
    background: color-mix(in oklch, var(--ink) 14%, transparent);
  }
  .road li.done:not(:last-child)::after {
    background: var(--ok);
  }
  .dot {
    flex: none;
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 36%, transparent);
  }
  button.dot:hover {
    background: var(--tint2);
  }
  .done .dot {
    background: var(--ok);
    box-shadow: none;
    color: var(--bg-page);
  }
  .done b {
    color: var(--t2);
    font-weight: 500;
  }
  .road .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  .late small {
    color: var(--ink);
    font-weight: 500;
  }
  @media (max-width: 32.5em) {
    .road li {
      flex-wrap: wrap;
    }
    .road li:not(:last-child)::after {
      bottom: -7px;
    }
    .road .mid {
      flex-basis: calc(100% - 42px);
    }
    .road .b {
      margin: -4px 0 12px 42px;
    }
  }
  .wk {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 8px;
    margin: 18px 0;
  }
  .wk span {
    display: grid;
    grid-template-rows: 52px auto;
    align-items: end;
    justify-items: center;
    gap: 6px;
  }
  .wk i {
    width: 100%;
    min-height: 3px;
    border-radius: 6px;
    background: var(--light);
    transform-origin: bottom;
    animation: growy 0.6s var(--ease) both;
    animation-delay: calc(var(--i) * 50ms);
  }
  .wk .none {
    background: var(--field);
  }
  .kv {
    display: grid;
    grid-template-columns: minmax(6.875rem, auto) minmax(0, 1fr);
    gap: 9px 20px;
  }
  dt {
    color: var(--t2);
  }
  dd {
    text-align: right;
    overflow-wrap: anywhere;
    font-variant-numeric: tabular-nums;
  }
  .chg {
    display: flex;
    gap: 8px;
    margin-top: 14px;
  }
  .chg :global(svg) {
    margin-top: 4px;
  }
  details {
    margin-top: 14px;
  }
  .abs {
    display: grid;
    grid-template-columns: fit-content(45%) minmax(0, 1fr) auto;
    gap: 9px 20px;
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--field);
  }
  .abs li {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: baseline;
  }
  .abs small {
    text-align: right;
  }
  @media (max-width: 30em) {
    .abs {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .abs li {
      row-gap: 2px;
    }
    .abs small {
      grid-area: 1 / 2;
    }
  }
  .row .mid {
    display: grid;
  }
  .row > :global(svg) {
    color: var(--t2);
  }
  .pad {
    padding: 0 12px;
  }
  .ct button,
  h3 button {
    padding: 0;
    border: 0;
    background: none;
  }
  .pa {
    display: flex;
    gap: 16px;
  }
  .pa label {
    cursor: pointer;
  }
  .pa label:focus-within {
    outline: 2px solid var(--focus);
  }
  h3 {
    display: flex;
    justify-content: space-between;
    margin: 22px 0 12px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .lg {
    margin-top: 16px;
  }
</style>
