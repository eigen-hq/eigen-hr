<script lang="ts">
  // The whole team at once: a list from the payroll office or a spreadsheet,
  // dropped, chosen or pasted. It shows who was found and asks only for what
  // is missing before anybody is entered.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { data, Doing, go, lastAct, money, num, t, tell, upload, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Entered } from "../api.ts";
  import { longDay } from "../words.ts";
  import { cents, decimal } from "./number.ts";
  let { me, onclose }: { me: Me; onclose: () => void } = $props();
  type Entry = Entered["entry"];
  type Row = { e: Entry; notes: NonNullable<Entered["notes"]>; skip: string; out: boolean; first: boolean };
  let rows = $state<Row[]>(), strange = $state.raw<string[]>([]), byEye = $state(false), pasted = $state(""), box = $state<HTMLElement>();
  const doing = new Doing(), rules = data(() => api.getRules({}), ["settings"]);
  const full = $derived((rules.value?.settings.weekly ?? 2400) / 60);

  const read = (from: { file?: File; words?: string }) =>
    doing.do(async () => {
      const l = await api.readStaffList(from.file ? { file: (await upload(from.file)).id } : { words: from.words });
      strange = l.strange ?? [];
      byEye = !!l.byEye;
      // Who needs a word first stays on top, also once it is said.
      rows = l.people.map((x) => ({ e: x.entry, notes: x.notes ?? [], skip: x.skip ?? "", out: false, first: !!x.notes?.some((n) => n.stops) })).sort((a, b) => +b.first - +a.first);
    }, true);
  const take = (d?: DataTransfer | null) => (d?.files.length ? void read({ file: d.files[0]! }) : d?.getData("text").trim() ? void read({ words: d.getData("text") }) : undefined);

  const here = $derived((rows ?? []).filter((r) => r.skip === "here")), gone = $derived((rows ?? []).filter((r) => r.skip === "gone"));
  const all = $derived((rows ?? []).filter((r) => !r.skip)), going = $derived(all.filter((r) => !r.out));
  const stops = $derived(going.filter((r) => r.notes.some((n) => n.stops)));
  const noLeave = $derived(going.filter((r) => r.e.left === undefined && r.e.start && r.e.start.slice(0, 4) < String(new Date().getFullYear())).length);

  const dates = ["start", "end", "until", "born", "trialTo"], numbers = ["hours", "days", "leave", "left", "overtime"], asks = [...dates, ...numbers, "name", "pay"];
  const labels: Record<string, string> = { start: t("Erster Tag", "First day"), end: t("Letzter Tag", "Last day"), until: t("Befristet bis", "Fixed until"), born: t("Geburtstag", "Date of birth"), hours: t("Stunden in der Woche", "Hours a week"), days: t("Tage in der Woche", "Days a week"), leave: t("Urlaubstage im Jahr", "Days of leave a year"), left: t("Resturlaub heute", "Leave left today"), overtime: t("Stunden auf dem Zeitkonto", "Hours on the time account"), pay: t("Gehalt", "Pay"), name: t("Name", "Name") };
  /** Said by hand: the note about it is done. */
  function set(r: Row, field: string, v: string) {
    const value = dates.includes(field) ? v || undefined : field === "name" ? v.trim() || undefined : field === "pay" ? cents(v) : decimal(v);
    if (value === undefined) return;
    Object.assign(r.e, { [field]: value });
    r.notes = r.notes.filter((n) => n.field !== field);
  }
  const about = (r: Row) => [r.e.title || r.e.team, r.e.start ? t(`seit ${longDay(r.e.start)}`, `since ${longDay(r.e.start)}`) : ""].filter(Boolean).join(", ");
  const facts = (r: Row) => [`${num(r.e.hours || full)} ${t("Std.", "hrs")}`, r.e.pay ? money(r.e.pay) + (r.e.payPer === "hour" ? t(" je Stunde", " an hour") : "") : ""].filter(Boolean).join(", ");

  const enter = () => {
    if (stops.length) return box?.querySelector<HTMLInputElement>(".r.stop input")?.focus();
    void doing.do(async () => {
      const done = (await api.enterStaff({ people: going.map((r) => $state.snapshot(r.e)) as Entry[] })).people.length, act = lastAct();
      const open = (await api.listOpenBalances({})).people.length;
      tell(done === 1 ? t("Eine Akte steht. Urlaub und Zeiten rechne ich ab jetzt von selbst.", "One file is set. From now on I work out leave and times by myself.") : t(`${done} Akten stehen. Urlaub und Zeiten rechne ich ab jetzt von selbst.`, `${done} files are set. From now on I work out leave and times by myself.`), { act, button: open ? { label: t("Resturlaub eintragen", "Enter leave left"), press: () => go("/people?left=1") } : undefined });
      onclose();
    }, true);
  };
  const files = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");
  let over = $state(false);
</script>

<!-- While this is open, a file dropped anywhere on the page is the list. -->
<svelte:window
  ondragentercapture={(e) => files(e) && !rows && (e.stopPropagation(), (over = true))}
  ondragovercapture={(e) => files(e) && !rows && (e.stopPropagation(), e.preventDefault())}
  ondragleavecapture={(e) => files(e) && !e.relatedTarget && (over = false)}
  ondropcapture={(e) => files(e) && !rows && (e.stopPropagation(), e.preventDefault(), (over = false), take(e.dataTransfer))}
  onpastecapture={(e) => !rows && !doing.now && e.clipboardData?.files.length && (e.stopPropagation(), e.preventDefault(), take(e.clipboardData))}
/>

{#snippet person(r: Row)}
  {@const bad = r.notes.some((n) => n.stops)}
  <li class="r" class:stop={bad && !r.out} class:out={r.out}>
    <Avatar name={r.e.name || "?"} size={36} />
    <div class="mid">
      <b>{r.e.name || t("Ohne Namen", "No name")}</b><small>{about(r)}</small>
      {#if !r.out}
        {#each r.notes as n, i (n.field + i)}
          <p class="note">{n.words}</p>
          {#if asks.includes(n.field) && r.notes.findIndex((x) => x.field === n.field) === i && !(n.field === "name" && r.e.name)}
            <label class="fix"><span>{labels[n.field]}</span><input class="in" type={dates.includes(n.field) ? "date" : "text"} inputmode={numbers.includes(n.field) || n.field === "pay" ? "decimal" : undefined} placeholder={n.field === "hours" ? num(full) : n.field === "days" ? "5" : ""} onchange={(e) => set(r, n.field, e.currentTarget.value)} /></label>
          {/if}
        {/each}
      {/if}
    </div>
    <small class="facts">{facts(r)}</small>
    <button class="b q round" aria-label={r.out ? t(`${r.e.name} doch eintragen`, `Enter ${r.e.name} after all`) : t(`${r.e.name} weglassen`, `Leave out ${r.e.name}`)} title={r.out ? t("Doch eintragen", "Enter after all") : t("Weglassen", "Leave out")} onclick={() => (r.out = !r.out)}><Icon name={r.out ? "undo" : "x"} size={13} /></button>
  </li>
{/snippet}

<Sheet wide title={rows ? (all.length === 1 ? t("Einen Menschen gefunden", "Found one person") : t(`${num(all.length)} Menschen gefunden`, `Found ${num(all.length)} people`)) : t("Alle auf einmal eintragen", "Enter everyone at once")} {onclose}>
  <div class="stack" bind:this={box}>
    {#if !rows}
      <div class="zone" class:over class:busy={doing.now}>
        <Mascot mood={doing.now ? "think" : over ? "wow" : "listen"} size={64} ring />
        <p class="t-title">{doing.now ? t("Ich lese die Liste", "I am reading the list") : over ? t("Einfach loslassen", "Just let go") : t("Gib mir eure Mitarbeiterliste", "Give me your list of staff")}</p>
        <p class="says">{doing.now ? t("Das dauert nur einen Moment.", "This only takes a moment.") : me.model ? t("Die vom Lohnbüro, eine Excel-Tabelle, ein PDF oder ein Foto davon.", "The one from your payroll office, an Excel table, a PDF or a photo of it.") : t("Die vom Lohnbüro oder eine Excel-Tabelle.", "The one from your payroll office, or an Excel table.")}</p>
        {#if !doing.now}<label class="b p l file">{t("Datei auswählen", "Choose a file")}<input type="file" class="vh" accept={me.model ? ".xlsx,.xls,.ods,.csv,.tsv,.txt,.pdf,.docx,image/*" : ".xlsx,.xls,.ods,.csv,.tsv,.txt"} onchange={(e) => e.currentTarget.files?.[0] && read({ file: e.currentTarget.files[0] })} /></label>{/if}
      </div>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      <label class="field"><span>{t("Oder Zeilen aus einer Tabelle kopieren und hier einfügen", "Or copy rows from a table and paste them here")}</span><textarea class="rowsin" bind:value={pasted} disabled={doing.now} placeholder={t("Name\tEintritt\tStunden", "Name\tStart\tHours")} onpaste={() => setTimeout(() => pasted.trim() && read({ words: pasted }))}></textarea></label>
      <p class="small t2">{t("Name und erster Tag genügen. Stunden, Gehalt, Resturlaub, Bankverbindung und Leitung nehme ich mit, wenn sie dabeistehen. Die Datei lösche ich, sobald alle eingetragen sind.", "Name and first day are enough. Hours, pay, leave left, bank account and lead come along if they are in it. I delete the file once everyone is entered.")}</p>
    {:else}
      <div class="says sum">
        {#if byEye}<p>{t("Das habe ich aus einem Bild oder Text abgeschrieben. Sieh die Zahlen bitte einmal durch.", "I copied this from a picture or text. Please look the numbers over once.")}</p>{/if}
        {#if stops.length}<p>{stops.length === 1 ? t("Bei einer Zeile brauche ich noch etwas von dir.", "One line still needs something from you.") : t(`Bei ${num(stops.length)} Zeilen brauche ich noch etwas von dir.`, `${num(stops.length)} lines still need something from you.`)}</p>
        {:else if going.length}<p>{t("Alles da, was ich brauche. Noch ist nichts eingetragen.", "Everything I need is there. Nothing is entered yet.")}</p>{/if}
        {#if noLeave}<p>{noLeave === 1 ? t("Bei einer Person steht der Resturlaub nicht dabei, den frage ich danach.", "For one person the leave left is not given, I ask for it afterwards.") : t(`Bei ${num(noLeave)} steht der Resturlaub nicht dabei, den frage ich danach in einem Rutsch.`, `For ${num(noLeave)} the leave left is not given, I ask for it afterwards in one go.`)}</p>{/if}
      </div>
      {#if all.length}<ul class="list">{#each all as r (r)}{@render person(r)}{/each}</ul>{/if}
      {#if here.length}<p class="small t2">{here.length === 1 ? t(`${here[0]!.e.name} hat schon eine Akte und bleibt, wie sie ist.`, `${here[0]!.e.name} has a file already, which stays as it is.`) : t(`${num(here.length)} haben schon eine Akte, die bleibt, wie sie ist: ${here.map((r) => r.e.name).join(", ")}.`, `${num(here.length)} have a file already, which stays as it is: ${here.map((r) => r.e.name).join(", ")}.`)}</p>{/if}
      {#if gone.length}<p class="small t2">{gone.length === 1 ? t(`${gone[0]!.e.name} arbeitet nicht mehr hier, das lasse ich weg.`, `${gone[0]!.e.name} no longer works here, I leave that out.`) : t(`${num(gone.length)} arbeiten nicht mehr hier und fallen weg: ${gone.map((r) => r.e.name).join(", ")}.`, `${num(gone.length)} no longer work here and are left out: ${gone.map((r) => r.e.name).join(", ")}.`)}</p>{/if}
      {#if strange.length}<p class="small t2">{t(`Diese Spalten habe ich nicht verstanden und nicht übernommen: ${strange.join(", ")}.`, `I did not understand these columns and left them out: ${strange.join(", ")}.`)}</p>{/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {/if}
  </div>
  {#snippet foot()}
    {#if rows}
      <button class="b p l" disabled={doing.now || !going.length} onclick={enter}>{stops.length ? t("Zeig mir, was fehlt", "Show me what is missing") : going.length === 1 ? t("Eintragen", "Enter it") : t(`Alle ${num(going.length)} eintragen`, `Enter all ${num(going.length)}`)}</button>
      <button class="b q l" disabled={doing.now} onclick={() => ((rows = undefined), (pasted = ""))}>{t("Andere Liste", "Another list")}</button>
    {:else}
      <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
    {/if}
  {/snippet}
</Sheet>

<style>
  .zone {
    display: grid;
    justify-items: center;
    gap: 10px;
    padding: 28px var(--s4);
    border: 2px dashed color-mix(in oklch, var(--ink) 20%, transparent);
    border-radius: var(--r-card);
    text-align: center;
    transition:
      border-color var(--d1) var(--ease),
      background var(--d1) var(--ease);
  }
  .zone.over {
    border-color: var(--ink);
    background: var(--tint-ink);
  }
  .zone.busy {
    border-style: solid;
  }
  .file {
    position: relative;
    margin-top: 6px;
    cursor: pointer;
  }
  .rowsin {
    min-height: 72px;
    white-space: pre;
  }
  .sum {
    display: grid;
    gap: 4px;
  }
  .r {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto auto;
    gap: 12px;
    padding: 12px 0;
    border-top: 1px solid var(--field);
  }
  .r:first-child {
    border-top: 0;
  }
  .mid {
    display: grid;
    align-content: center;
    min-height: 36px;
  }
  .out > :global(:not(.b)) {
    opacity: 0.4;
  }
  .out b {
    text-decoration: line-through;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .facts {
    align-self: start;
    padding-top: 10px;
    font-variant-numeric: tabular-nums;
  }
  .note {
    margin-top: 6px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .stop .note {
    color: var(--ink);
  }
  .fix {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    margin-top: 8px;
    font-size: var(--t-sm);
  }
  .fix span {
    min-width: 8.75rem;
    color: var(--t2);
  }
  .fix input.in {
    width: 10.625rem;
  }
  @media (max-width: 45em) {
    .r {
      grid-template-columns: auto minmax(0, 1fr) auto;
      row-gap: 4px;
    }
    .facts {
      grid-column: 2;
      grid-row: 2;
      padding: 0;
    }
  }
</style>
