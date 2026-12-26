<script lang="ts">
  // A month for the payroll: worked out by itself, what is open named, and
  // one press to hand it over. The payroll itself is someone else's work.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, day, Doing, money, month as monthYear, num, t, tell, titled, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Month } from "../api.ts";
  import { contracts, days, hours, longDay, missing, monthName, part } from "../words.ts";
  import { cents } from "../parts/number.ts";
  import Slips from "../parts/Slips.svelte";
  let { me }: { me: Me } = $props();
  const month = part(1) || undefined;
  const one = data(() => api.getMonth({ month }), ["days", "absences", "months", "extras", "terms", "payfacts", "people"]);
  const rules = data(() => api.getRules({}), ["settings"]);
  const m = $derived(one.value);
  titled(() => m && t(`Lohn ${monthYear(m.first)}`, `Payroll ${monthYear(m.first)}`));
  const key = $derived(m?.first.slice(0, 7) ?? "");
  const files = data(async () => (key ? api.getMonthFiles({ month: key }) : undefined), ["days", "absences", "months", "extras", "settings"]);
  const slips = data(async () => (key ? api.getPayslips({ month: key }) : undefined), ["payslips", "terms", "extras", "notes", "people"]);
  const step = (n: number) => {
    const d = new Date(m!.first + "T12:00:00Z");
    d.setUTCMonth(d.getUTCMonth() + n);
    return d.toISOString().slice(0, 7);
  };
  const running = $derived(key >= new Date().toISOString().slice(0, 7));
  // A month goes out from ten days before its end: the payroll office often waits before it is over.
  const from = $derived.by(() => {
    if (!m) return "";
    const end = new Date(m.first + "T12:00:00Z");
    end.setUTCMonth(end.getUTCMonth() + 1, -10);
    return end.toISOString().slice(0, 10);
  });
  const early = $derived(new Date().toLocaleDateString("sv") < from);
  type Row = Month["rows"][number];
  const cols: [keyof Row, string, (v: number) => string][] = [
    ["worked", t("Gearbeitet", "Worked"), hours], ["due", t("Vereinbart", "Agreed"), hours], ["extra", t("Mehrarbeit", "Overtime"), hours], ["leave", t("Urlaub", "Leave"), num], ["sick", t("Krank", "Sick"), num], ["sickNo", t("Krank, Kasse zahlt", "Sick, insurer pays"), num], ["child", t("Kind krank", "Sick child"), num],
    ["unpaid", t("Unbezahlt", "Unpaid"), num], ["night", t("Nacht", "Night"), hours], ["sunday", t("Sonntag", "Sunday"), hours], ["holiday", t("Feiertag", "Holiday"), hours],
  ];
  const shown = $derived(cols.filter(([k], i) => i < 2 || m?.rows.some((r) => r[k])));
  const news = (n: Month["news"][number]) =>
    n.kind === "late" ? t(`Nachtrag für ${monthName(n.day!)}: ${n.late}`, `Late for ${monthName(n.day!)}: ${n.late}`) : n.kind === "came" ? t(`fängt am ${longDay(n.day!)} an`, `starts on ${longDay(n.day!)}`) : n.kind === "left" ? t(`letzter Tag ${longDay(n.day!)}`, `last day ${longDay(n.day!)}`) : n.kind === "facts" ? t("hat neue Angaben für den Lohn", "has new details for the payroll") : t(`ab ${longDay(n.day!)}: ${hours(n.weekly ?? 0).replace(":00", "")} in der Woche, ${money(n.pay ?? 0)} ${n.payPer === "hour" ? "je Stunde" : "im Monat"}${n.term && contracts[n.term] ? `, ${contracts[n.term]!.de.toLowerCase()}` : ""}`, `from ${longDay(n.day!)}: ${hours(n.weekly ?? 0).replace(":00", "")} a week, ${money(n.pay ?? 0)} ${n.payPer === "hour" ? "an hour" : "a month"}`);
  // Who has new details is one line, however many they are.
  const told = $derived((m?.news ?? []).filter((n) => n.kind === "facts"));
  const single = $derived((m?.news ?? []).filter((n) => n.kind !== "facts" || told.length < 3));
  const gap = (g: Month["open"][number]) => (g.kind === "days" ? (g.count === 1 ? t("Ein Tag ist noch nicht bestätigt", "One day is not confirmed yet") : t(`${g.count} Tage sind noch nicht bestätigt`, `${g.count} days are not confirmed yet`)) : g.kind === "asked" ? t("Ein Urlaubswunsch ist noch offen", "A wish for leave is still open") : t(`Es fehlt: ${missing[g.what ?? ""]?.de ?? g.what}`, `Missing: ${missing[g.what ?? ""]?.en ?? g.what}`));
  const gaps = $derived([...Map.groupBy(m?.open ?? [], (g) => g.person)]);
  const doing = new Doing();
  let handing = $state(false), note = $state(""), adds = $state(false), extra = $state(false), who = $state(""), title = $state(""), amount = $state(""), what = $state("money");
  // Where the payroll goes is asked right here, the first time it goes anywhere.
  let mail = $state("");
  const hand = (send = true) => doing.do(async () => (send && !to && (await api.namePayroll({ mail: mail.trim() })), one.set(await api.handOverMonth({ month: key, note: note.trim() || undefined })), (handing = false), tell(to || send ? t("Ist unterwegs. Der Monat ist jetzt zu.", "On its way. The month is closed now.") : t("Der Monat ist zu.", "The month is closed."))), true);
  const resend = () => doing.do(async () => (await api.sendMailAgain({ id: m!.lost! }), tell(t("Ist noch einmal unterwegs.", "On its way once more.")), one.again()));
  const back = () => doing.do(async () => (one.set(await api.takeMonthBack({ month: key })), tell(t("Der Monat ist wieder offen. Sag dem Lohnbüro Bescheid.", "The month is open again. Tell who runs the payroll."), { undo: true })));
  const put = () =>
    doing.do(async () => {
      await api.keepExtra({ person: who, month: key, title: title.trim(), ...(what === "money" ? { cents: cents(amount) } : { minutes: Math.round((Number(amount.replace(",", ".")) || 0) * 60) }) });
      extra = false;
      title = amount = "";
      one.again();
    }, true);
  const drop = (x: Month["extras"][number]) => doing.do(async () => (await api.keepExtra({ id: x.id }), tell(t("Weg.", "Gone."), { undo: true }), one.again()));
  const to = $derived(rules.value?.settings.adviser ?? "");
  function load(f: { name: string; type: string; data: unknown }) {
    const raw = Uint8Array.from(atob(String(f.data)), (c) => c.charCodeAt(0)), a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([raw], { type: f.type }));
    a.download = f.name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }
  const lack: Record<string, string> = { adviser: t("Beraternummer", "adviser number"), client: t("Mandantennummer", "client number"), hours: t("Lohnart für Stunden", "wage type for hours") };
  const totals = $derived(m && (m.rows.length || !m.unknown?.length) ? { hours: m.rows.reduce((a, r) => a + r.worked, 0), sick: m.rows.reduce((a, r) => a + r.sick + r.sickNo, 0), leave: m.rows.reduce((a, r) => a + r.leave, 0) } : undefined);
</script>

<div class="page">
  {#if one.fault}<Fault fault={one.fault} again={one.again} />
  {:else if !m}<div class="wait tall"></div>
  {:else}
    <header class="head headrow">
      <div>
        <p class="eyebrow">{t("Lohn", "Payroll")}, {monthYear(m.first)}</p>
        <h1 class="headline">{m.sent ? (m.late?.length ? t(`Nach der Übergabe hat sich etwas geändert.`, `Something changed after the hand-over.`) : t(`${monthName(m.first)} ist übergeben.`, `${monthName(m.first)} is handed over.`)) : running ? t(`${monthName(m.first)} läuft noch.`, `${monthName(m.first)} is still running.`) : m.open.length ? (gaps.length === 1 ? t(`Bei ${gaps[0]![1][0]!.name} fehlt noch etwas.`, `Something is missing for ${gaps[0]![1][0]!.name}.`) : t(`Bei ${gaps.length} Menschen fehlt noch etwas.`, `Something is missing for ${gaps.length} people.`)) : t(`${monthName(m.first)} ist fertig.`, `${monthName(m.first)} is ready.`)}</h1>
        <p class="lead">{m.sent ? t(`Übergeben ${day(m.sent)}${m.sentTo ? ` an ${m.sentTo}` : ""}.`, `Handed over ${day(m.sent)}${m.sentTo ? ` to ${m.sentTo}` : ""}.`) : early ? t(`Bis hierhin ist alles zusammengerechnet. Übergeben kannst du ihn ab dem ${longDay(from)}.`, `Everything is added up so far. You can hand it over from ${longDay(from)}.`) : running ? t("Wartet das Lohnbüro schon? Dann übergib ihn jetzt. Was danach noch kommt, geht mit dem nächsten Monat von selbst mit.", "Is the payroll office waiting? Then hand it over now. What comes after goes along with the next month by itself.") : t("Stunden, Urlaub, Krankheit und Zuschläge sind zusammengerechnet. Die Abrechnung selbst macht euer Lohnbüro.", "Hours, leave, sickness and extra pay are added up. Your payroll office does the payroll itself.")}</p>
      </div>
      <div class="acts">
        <a class="b round" href="/payroll/{step(-1)}" aria-label={t("Monat davor", "Month before")}><Icon name="back" size={14} /></a>
        <a class="b round" href="/payroll/{step(1)}" aria-label={t("Monat danach", "Month after")}><Icon name="arrow" size={14} /></a>
        {#if m.sent}<button class="b l" disabled={doing.now} onclick={back}>{t("Wieder öffnen", "Open again")}</button>
        {:else if !early}<button class="b p l" onclick={() => ((mail ||= files.value?.maybe ?? ""), (handing = true))}><Icon name="mail" size={14} />{t("Übergeben", "Hand over")}</button>{/if}
      </div>
    </header>

    {#if m.lost}
      <section class="card need">
        <p class="t-title">{t("Die Mail ist nicht angekommen", "The mail did not arrive")}</p>
        <p class="says gap">{t(`Der Mailserver hat sie mehrmals nicht angenommen. ${m.sentTo ?? "Das Lohnbüro"} hat die Zahlen also noch nicht.`, `The mail server did not take it, several times. So ${m.sentTo ?? "the payroll office"} does not have the numbers yet.`)}</p>
        <div class="acts gap"><button class="b p l" disabled={doing.now} onclick={resend}>{t("Noch einmal schicken", "Send it again")}</button></div>
      </section>
    {/if}
    {#if m.late?.length}
      <section class="card need"><p class="t-title">{t("Das weiß das Lohnbüro noch nicht", "The payroll office does not know this yet")}</p><p class="says gap">{t(`Bei ${m.late.join(", ")} hat sich seit der Übergabe etwas geändert. Was den Lohn betrifft, geht mit dem nächsten Monat von selbst mit. Nur wenn es eilt: Öffne den Monat und übergib ihn noch einmal.`, `Something changed for ${m.late.join(", ")} since the hand-over. What matters for the pay goes along with the next month by itself. Only if it is urgent: open the month and hand it over again.`)}</p></section>
    {/if}

    {#if slips.value && (m.sent || slips.value.slips.length)}{@render returned()}{/if}

    {#if (gaps.length || m.news.length) && !m.sent}
      <div class="grid2">
        {#if gaps.length}
          <section class="card" class:need={!running}>
            <h2 class="ct"><Icon name="todo" />{t("Noch offen", "Still open")}</h2>
            <ul class="gaps">{#each gaps as [p, gs] (p)}<li><Avatar name={gs[0]!.name} size={32} /><div><b>{gs[0]!.name}</b>{#each gs as g, i (i)}<small>{gap(g)}</small>{/each}</div><a class="b" href={gs.some((g) => g.kind === "days") ? `/time?person=${p}` : `/people/${p}`}>{t("Klären", "Clear it up")}</a></li>{/each}</ul>
            <p class="mute small">{t("Nichts davon hält die Übergabe auf. An offene Tage erinnere ich jeden Montag.", "None of it stops the hand-over. I remind people of open days every Monday.")}</p>
          </section>
        {/if}
        {#if m.news.length}
          <section class="card">
            <h2 class="ct"><Icon name="info" />{t("Neu für das Lohnbüro", "New for the payroll office")}</h2>
            <ul class="gaps">{#each single as n, i (i)}<li><Avatar name={n.name} size={32} /><div><b>{n.name}</b><small>{news(n)}</small></div></li>{/each}
              {#if told.length > 2}<li><span class="ic"><Icon name="team" size={15} /></span><div><b>{t(`${told.length} Menschen haben neue Angaben`, `${told.length} people have new details`)}</b><small>{told.map((n) => n.name).join(", ")}</small></div></li>{/if}</ul>
          </section>
        {/if}
      </div>
    {/if}

    {#if totals}
      <div class="tot">
        <section class="card"><small>{t("Gearbeitet", "Worked")}</small><p class="t-num">{hours(totals.hours)}</p></section>
        <section class="card"><small>{t("Urlaub", "Leave")}</small><p class="t-num">{days(totals.leave)}</p></section>
        <section class="card"><small>{t("Krank", "Sick")}</small><p class="t-num">{days(totals.sick)}</p></section>
      </div>
    {/if}

    <section class="card">
      <h2 class="ct"><Icon name="team" />{t("Alle im Überblick", "Everyone at a glance")}</h2>
      {#if m.unknown?.length}<p class="says small gap">{t(`Vor dieser App liegt der Monat für ${m.unknown.join(", ")}. Von ihren Stunden und Fehltagen steht hier nichts.`, `The month was before this app for ${m.unknown.join(", ")}. Their hours and days away are not in here.`)}</p>{/if}
      {#if m.rows.length}<div class="scroll">
        <table>
          <thead><tr><th>{t("Wer", "Who")}</th>{#each shown as [k, w] (k)}<th>{w}</th>{/each}</tr></thead>
          <tbody>{#each m.rows as r (r.person)}<tr><th scope="row"><a href="/people/{r.person}"><Avatar name={r.name} size={24} />{r.name}</a></th>{#each shown as [k, , f] (k)}<td class:zero={!r[k]}>{r[k] ? f(r[k] as number) : "–"}</td>{/each}</tr>{/each}</tbody>
        </table>
      </div>{/if}
    </section>

    <div class="grid2">
      <section class="card">
        <h2 class="ct"><Icon name="plus" />{t("Einmal dazu", "One-offs")}{#if !m.sent}<button class="lk end" onclick={() => ((who = m!.rows[0]?.person ?? ""), (extra = true))}>{t("Eintragen", "Enter one")}</button>{/if}</h2>
        {#each m.extras as x (x.id)}<div class="ex"><span>{m.rows.find((r) => r.person === x.person)?.name ?? ""}</span><span class="t2">{x.title}</span><b>{x.cents ? money(x.cents) : hours(x.minutes)}</b>{#if !m.sent}<button class="b q round" aria-label={t("Weg damit", "Remove")} onclick={() => drop(x)}><Icon name="x" size={12} /></button>{/if}</div>
        {:else}<p class="mute">{t("Keine Prämien und keine ausgezahlten Überstunden.", "No bonuses and no overtime paid out.")}</p>{/each}
      </section>
      <section class="card">
        <h2 class="ct"><Icon name="files" />{t("Dateien für das Lohnbüro", "Files for the payroll office")}</h2>
        <div class="acts">{#each files.value?.files ?? [] as f (f.name)}<button class="b l" onclick={() => load(f)}><Icon name="backup" size={14} />{f.name}</button>{/each}</div>
        {#if files.value?.lacks.length}<p class="says small gap">{t(`Für die Datei mit den DATEV-Lohnarten fehlt noch: ${files.value.lacks.map((x) => lack[x] ?? x).join(", ")}. Dein Lohnbüro kennt die Nummern.`, `The DATEV file still needs: ${files.value.lacks.map((x) => lack[x] ?? x).join(", ")}. Your payroll office knows the numbers.`)} <a class="lk" href="/settings#payroll">{t("Eintragen", "Enter them")}</a></p>{/if}
      </section>
    </div>
    {#if slips.value && !m.sent && !slips.value.slips.length}{@render returned()}{/if}
    <a class="card go" href="/payroll/raise"><span><b class="t-title">{t("Gehaltsrunde", "Pay round")}</b><small>{t("Sehen, was alle bekommen und seit wann, und in einem Schritt anheben.", "See what everyone gets and since when, and raise it in one step.")}</small></span><Icon name="arrow" size={14} /></a>
  {/if}
</div>

{#snippet returned()}<Slips month={key} all={slips.value!} sent={m?.sent} {to} again={slips.again} />{/snippet}

{#if handing && m}
  <Sheet title={t(`${monthName(m.first)} übergeben`, `Hand over ${monthName(m.first)}`)} onclose={() => (handing = false)}>
    <div class="stack">
      {#if to}
        <p class="says">{t(`Alle Zahlen gehen mit den Dateien an ${to}. Danach ist der Monat zu: Wer noch etwas ändern will, muss dich fragen.`, `All numbers go to ${to} with the files. The month is closed after that: whoever wants to change something has to ask you.`)}</p>
      {:else}
        <p class="says">{t("Wer rechnet bei euch den Lohn ab? Alle Zahlen und die Tabelle gehen dorthin, danach ist der Monat zu. Die Adresse merke ich mir.", "Who runs your payroll? All numbers and the table go there, and the month is closed after that. I remember the address.")}</p>
        <label class="field"><span>{t("Mailadresse des Lohn- oder Steuerbüros", "Mail address of the payroll or tax office")}</span><input type="email" autocomplete="off" bind:value={mail} placeholder="lohn@…" /></label>
      {/if}
      {#if files.value?.words}<div class="also"><p class="says small">{t("Das schreibe ich dem Lohnbüro:", "I write this to the payroll office:")}</p><p class="says mail">{files.value.words}</p></div>{/if}
      {#if adds}<label class="field"><span>{t("Das kommt an den Anfang", "This goes at the start")}</span><!-- svelte-ignore a11y_autofocus --><textarea bind:value={note} rows="2" autofocus></textarea></label>
      {:else}<button class="b q" onclick={() => (adds = true)}><Icon name="plus" size={14} />{t("Etwas dazuschreiben", "Add something")}</button>{/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#snippet foot()}<button class="b p l" disabled={doing.now || (!to && !/^\S+@\S+\.\S+$/.test(mail.trim()))} onclick={() => hand()}>{t("Schicken und schließen", "Send and close")}</button>{#if !to}<button class="b l" disabled={doing.now} onclick={() => hand(false)}>{t("Nur schließen", "Only close")}</button>{/if}<button class="b q l" onclick={() => (handing = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}
{#if extra && m}
  <Sheet title={t("Einmal dazu", "A one-off")} onclose={() => (extra = false)}>
    <div class="stack">
      <label class="field"><span>{t("Für wen?", "For whom?")}</span><select bind:value={who}>{#each m.rows as r (r.person)}<option value={r.person}>{r.name}</option>{/each}</select></label>
      <div class="seg" role="radiogroup" aria-label={t("Was?", "What?")}><button role="radio" aria-checked={what === "money"} onclick={() => (what = "money")}>{t("Prämie", "Bonus")}</button><button role="radio" aria-checked={what === "time"} onclick={() => (what = "time")}>{t("Überstunden auszahlen", "Pay out overtime")}</button></div>
      <div class="pair">
        <label class="field"><span>{what === "money" ? t("Betrag, brutto", "Amount, gross") : t("Stunden", "Hours")}</span><input inputmode="decimal" bind:value={amount} /></label>
        <label class="field"><span>{t("Wofür?", "What for?")}</span><input bind:value={title} /></label>
      </div>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#snippet foot()}<button class="b p l" disabled={doing.now || !title.trim() || !amount} onclick={put}>{t("Eintragen", "Enter it")}</button><button class="b q l" onclick={() => (extra = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .also {
    padding: 12px 14px;
    border-radius: var(--r-in, 14px);
    background: var(--field);
  }
  .mail {
    overflow-y: auto;
    max-height: 13rem;
    margin-top: 6px;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .also + button {
    justify-self: start;
  }
  .tall {
    height: 520px;
  }
  .gap {
    margin-top: 10px;
  }
  .gaps {
    display: grid;
    gap: 14px;
    margin-bottom: 14px;
  }
  .gaps li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .gaps div {
    display: grid;
    flex: 1 1 9rem;
    min-width: 0;
  }
  .ic {
    display: grid;
    flex: none;
    place-items: center;
    align-self: start;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--field);
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .tot {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s3);
  }
  .scroll {
    overflow-x: auto;
    margin: 0 calc(-1 * var(--s5));
    padding: 0 var(--s5);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  thead th {
    padding: 0 0 10px 20px;
    color: var(--t2);
    font-weight: 500;
    text-align: right;
  }
  thead th:first-child,
  tbody th {
    padding-left: 0;
    text-align: left;
  }
  tbody :is(td, th) {
    height: 42px;
    border-top: 1px solid var(--field);
    font-weight: 400;
  }
  td {
    padding-left: 20px;
    text-align: right;
  }
  tbody a {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    font-weight: 500;
  }
  .zero {
    color: var(--mute);
  }
  .ex {
    display: grid;
    grid-template-columns: 1fr 1.2fr auto 32px;
    align-items: center;
    gap: 12px;
    min-height: 40px;
  }
  .go {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  .go span {
    display: grid;
    gap: 4px;
  }
  .ct button {
    padding: 0;
    border: 0;
    background: none;
  }
  @media (max-width: 45em) {
    .tot {
      grid-template-columns: minmax(0, 1fr);
    }
    .tot .card {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
    }
    .tot .t-num {
      font-size: var(--t-title);
    }
  }
</style>
