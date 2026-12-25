<script lang="ts">
  // One accident: what was written down, what is still open, and the report to
  // the accident insurer as soon as it is needed. A person sends it.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first, go, t, tell, titled, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  import Asks from "../parts/accident/Asks.svelte";
  import ChangeSheet from "../parts/accident/ChangeSheet.svelte";
  import { on, portal, tables, when } from "../parts/accident/accident.ts";
  import Letterhead from "../parts/Letterhead.svelte";
  import Lost from "../parts/Lost.svelte";
  import { add, dayName, days, iso, longDay, part } from "../words.ts";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const one = data(() => api.getAccident({ id }), tables);
  const a = $derived(one.value);
  titled(() => a && t("Arbeitsunfall", "Accident at work"));
  const mine = $derived(a?.person === me.more.id), hr = $derived(!!me.more.hr);
  const its = $derived(a?.outside ? a.name : first(a?.name ?? "")), today = iso(new Date());
  const waits = $derived(!!a?.due && !a.reported);
  let skipped = $state<string[]>([]), change = $state(false), day = $state(today), words = $state("");
  const open = $derived(a?.asks.filter((x) => !skipped.includes(x.field)) ?? []);
  const by = (d: string) => `${dayName(d)}, ${longDay(d)}`;
  const lead = $derived.by(() => {
    if (!a) return "";
    if (a.outside) return a.reported ? t(`Bescheid gesagt am ${longDay(a.reported)}. Der Eintrag bleibt fünf Jahre hier.`, `Told on ${longDay(a.reported)}. The record stays here for five years.`) : t("Ist aufgeschrieben und bleibt fünf Jahre hier.", "It is written down and stays here for five years.");
    if (a.closed) return t(`Was genau war, steht nur bei ${its} und wer sich um Personal kümmert.`, `What happened exactly is between ${its} and who looks after people.`);
    if (a.reported) return t(`Der Unfallversicherung gemeldet am ${longDay(a.reported)}.`, `Reported to the accident insurer on ${longDay(a.reported)}.`);
    if (!a.due) return t("Ist aufgeschrieben und bleibt fünf Jahre hier. Mehr ist nicht zu tun.", "It is written down and stays here for five years. Nothing else is to do.");
    if (!hr) return t("Die Firma meldet ihn der Unfallversicherung. Hier liest du, was darin steht.", "The company reports it to the accident insurer. Here you read what it says.");
    return a.due < today ? t(`Das war bis ${by(a.due)} dran. Melde ihn trotzdem, auch später.`, `It was due by ${by(a.due)}. Report it anyway, later too.`) : a.due === today ? t("Heute muss die Unfallversicherung davon wissen.", "The accident insurer has to know today.") : t(`Bis ${by(a.due)} muss die Unfallversicherung davon wissen.`, `The accident insurer has to know by ${by(a.due)}.`);
  });
  // The report, or the entry as it was written down.
  const lines = $derived(
    a?.lines ??
      (a && !a.closed
        ? [
            { label: t("Name", "Name"), value: a.name },
            ...(a.outside ? [{ label: t("Von", "From"), value: a.firm === "none" ? t("zu Besuch oder als Kundschaft", "a visitor or customer") : (a.firm ?? ""), open: !a.firm }] : []),
            { label: t("Tag und Uhrzeit", "Day and time"), value: when(a), open: a.minute == null },
            { label: t("Ort", "Place"), value: [a.way ? t("auf dem Arbeitsweg", "on the way to or from work") : "", a.place].filter(Boolean).join(", "), open: !a.place },
            { label: t("Was passiert ist", "What happened"), value: a.what ?? "" },
            { label: t("Verletzung", "Injury"), value: a.injury ?? "", open: !a.injury },
            { label: t("Erste Hilfe", "First aid"), value: a.aid ?? "", open: !a.aid },
            { label: t("Gesehen von", "Seen by"), value: a.witness ?? "", open: !a.witness },
            ...(a.doctor ? [{ label: t("Behandelt von", "Treated by"), value: a.doctor }] : []),
            { label: t("Aufgeschrieben", "Written down"), value: t(`von ${a.by} am ${longDay(a.at.slice(0, 10))}`, `by ${a.by} on ${longDay(a.at.slice(0, 10))}`) },
          ]
        : []) as { label: string; value: string; open?: boolean }[],
  );
  const doing = new Doing();
  const copy = () => doing.do(async () => (await navigator.clipboard.writeText(lines.map((l) => `${l.label}: ${l.open ? "" : l.value}`).join("\n")), tell(t("Kopiert.", "Copied."))));
  const reported = () => doing.do(async () => (await api.accidentReported({ id, on: day === today ? undefined : day }), tell(mine ? t("Gemeldet.", "Reported.") : t(`Gemeldet. ${its} bekommt eine Mail und kann alles nachlesen.`, `Reported. ${its} gets a mail and can read all of it.`), { undo: true }), one.again()), true);
  const link = (yes: boolean) => doing.do(async () => (await api.linkAccident({ id, yes }), tell(t("Danke.", "Thank you."), { undo: true }), one.again()), true);
  const learn = (w?: string) => doing.do(async () => (await api.learnFromAccident({ id, words: w }), tell(w ? t("Steht jetzt bei den Stichpunkten.", "It is among the points now.") : t("Gut, dann bleibt alles so.", "All right, then all stays like it is."), { undo: true }), one.again()), true);
  // Whoever leads them says what helps, not the person and not twice.
  const teach = $derived(!!a && !mine && !a.way && !a.learned && (hr ? !waits : !!me.more.lead));
  const told = () => doing.do(async () => (await api.accidentReported({ id }), tell(t("Erledigt.", "Done."), { undo: true }), one.again()), true);
</script>

<div class="page">
  {#if one.fault}<Lost fault={one.fault} again={one.again} to="/" all={t("Zum heutigen Tag", "To today")} />
  {:else if !a}<div class="wait tall"></div>
  {:else}
    <header class="head">
      <p class="eyebrow">{#if a.outside}{t("Von außerhalb", "From outside")}{:else}<a class="lk" href={mine ? "/me" : `/people/${a.person}`}>{mine ? t("Meine Akte", "My file") : a.name}</a>{/if}{#if hr}, <a class="lk" href="/accidents">{t("alle Unfälle", "all accidents")}</a>{/if}</p>
      <h1 class="headline">{mine ? t(`Dein Unfall ${on(a.day)}`, `Your accident ${on(a.day)}`) : a.outside ? t(`Unfall ${on(a.day)}: ${its}`, `Accident ${on(a.day)}: ${its}`) : t(`Der Unfall von ${its} ${on(a.day)}`, `${its}'s accident ${on(a.day)}`)}</h1>
      <p class="lead">{lead}</p>
    </header>
    <div class="cols">
      {#if a.closed}
        <section class="card"><p class="t-title">{when(a)}</p><p class="says gap">{[a.way ? t("Auf dem Arbeitsweg", "On the way to or from work") : "", a.place].filter(Boolean).join(", ") || t("Wo es war, steht noch nicht da.", "Where it was is not written down yet.")}</p></section>
      {:else}
        <article class="sheetp">
          <Letterhead />
          <h2>{a.lines ? t("Meldung an die Unfallversicherung", "Report to the accident insurer") : t("Eintrag im Verbandbuch", "Entry in the first-aid book")}</h2>
          <dl>{#each lines as l (l.label)}<div class:open={l.open}><dt>{l.label}</dt><dd>{l.value}{#if l.open}<i>{l.value ? ", " : ""}{t("noch offen", "still open")}</i>{/if}</dd></div>{/each}</dl>
        </article>
      {/if}
      <div class="stack side">
        {#if doing.fault}<section class="card"><Fault fault={doing.fault} small /></section>{/if}
        {#if a.link}
          <section class="card need">
            <p class="t-title">{a.link.asks}</p>
            <p class="says gap">{t("Wenn ja, zahlt die Unfallversicherung die Behandlung, und dauert es länger, muss die Firma den Unfall melden.", "If so, the accident insurance pays for the treatment, and if it takes longer the company has to report it.")}</p>
            <div class="acts gap"><button class="b l" disabled={doing.now} onclick={() => link(true)}>{t("Ja, davon", "Yes, from that")}</button><button class="b l" disabled={doing.now} onclick={() => link(false)}>{t("Nein", "No")}</button></div>
          </section>
        {/if}
        {#if open.length && !a.closed}
          <section class="card" class:need={waits}><Asks {id} asks={a.asks} bind:skipped ondone={one.set} again={one.again} /></section>
        {:else if waits && hr}
          <section class="card need">
            <p class="t-title">{a.asks.length ? t("Den Rest fragt dich die Seite", "The page asks you for the rest") : t("Alles da, jetzt melden", "All there, report it now")}</p>
            <p class="says gap">{t("Auf der Seite der Unfallversicherung trägst du ein, was in der Meldung steht. Ich schicke dort nichts hin.", "On the accident insurer's page you enter what the report says. I send nothing there.")}</p>
            <div class="acts gap">
              <a class="b p l" href={portal} target="_blank" rel="noreferrer"><Icon name="open" size={14} />{t("Seite öffnen", "Open the page")}</a>
              <button class="b l" onclick={copy}>{t("Alles kopieren", "Copy all")}</button>
            </div>
            <form class="acts sent" onsubmit={(e) => (e.preventDefault(), reported())}>
              <label class="field"><span>{t("Gemeldet am", "Reported on")}</span><input type="date" bind:value={day} min={a.day} max={today} required /></label>
              <button class="b l" disabled={doing.now}><Icon name="check" size={14} />{t("Ist gemeldet", "It is reported")}</button>
            </form>
            {#if skipped.length}<button class="b q back" onclick={() => (skipped = [])}>{t("Offene Fragen noch einmal", "The open questions once more")}</button>{/if}
          </section>
        {/if}
        {#if a.also?.length && waits}
          <section class="card"><h2 class="ct"><Icon name="todo" />{t("Denk auch daran", "Also remember")}</h2><ul class="also">{#each a.also as x (x)}<li>{x}</li>{/each}</ul></section>
        {/if}
        {#if a.says && !a.due && (a.outside || a.day >= add(today, -1))}<section class="card" class:need={a.outside && hr}><p class="says">{a.says}</p>{#if a.outside && hr}<div class="acts gap"><button class="b l" disabled={doing.now} onclick={told}><Icon name="check" size={14} />{t("Bescheid ist gesagt", "They are told")}</button></div>{/if}</section>{/if}
        {#if teach}
          <section class="card">
            <form class="stack" onsubmit={(e) => (e.preventDefault(), words.trim() && learn(words))}>
              <div><p class="t-title" id="lesson">{t("Was hilft, damit das nicht wieder passiert?", "What helps so that it does not happen again?")}</p><p class="says gap">{t("Um Schuld geht es nicht. Dein Satz kommt ohne Namen in die nächste Unterweisung.", "It is not about blame. Your sentence goes into the next safety briefing, without a name.")}</p></div>
              <input class="in" bind:value={words} maxlength="400" aria-labelledby="lesson" placeholder={t("Die langen Handschuhe hängen jetzt am Ofen", "The long gloves now hang by the oven")} />
              <div class="acts"><button class="b l" disabled={doing.now || !words.trim()}>{t("Aufnehmen", "Add it")}</button><button type="button" class="b q l" disabled={doing.now} onclick={() => learn()}>{t("Nichts zu ändern", "Nothing to change")}</button></div>
            </form>
          </section>
        {:else if a.lesson}
          <section class="card"><h2 class="ct"><Icon name="bk" />{a.learned === "taught" ? t("Steht jetzt in der Unterweisung", "Now in the safety briefing") : t("Was hilft", "What helps")}</h2><p>{a.lesson}</p></section>
        {/if}
        {#if !a.closed}
          <section class="card">
            {#if a.days}<p class="says">{t(`Wegen des Unfalls ${days(a.days)} krank, Wochenenden mitgezählt.`, `Sick for ${days(a.days)} because of it, weekends counted.`)}</p>{/if}
            <div class="acts" class:gap={a.days}>
              <button class="b l" onclick={() => print()}>{t("Drucken", "Print")}</button>
              {#if !a.reported}<button class="b q l" onclick={() => (change = true)}>{t("Etwas ändern", "Change something")}</button>{/if}
            </div>
          </section>
        {/if}
      </div>
    </div>
  {/if}
</div>
{#if change && a}<ChangeSheet {a} all={hr || mine || !!a.outside} onclose={() => (change = false)} ondone={one.set} />{/if}

<style>
  .tall {
    height: 520px;
  }
  .sheetp {
    min-width: 0;
    padding: clamp(24px, 6cqi, 64px);
    border-radius: var(--r-card);
    background: light-dark(#fff, var(--surface));
    box-shadow: var(--shadow-lg);
    overflow-wrap: anywhere;
  }
  .sheetp h2 {
    margin-bottom: 1em;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  dl > div {
    display: grid;
    grid-template-columns: minmax(7.5rem, 2fr) 3fr;
    gap: 4px 20px;
    padding: 10px 0;
    border-top: 1px solid var(--field);
    line-height: 1.5;
  }
  dt {
    color: var(--t2);
  }
  dd {
    white-space: pre-line;
  }
  dd i {
    color: var(--mute);
    font-style: normal;
  }
  .gap {
    margin-top: 12px;
  }
  .t-title + .gap {
    margin-top: 6px;
  }
  .sent {
    align-items: end;
    margin-top: 18px;
    padding-top: 16px;
    border-top: 1px solid var(--field);
  }
  .sent .field {
    flex: 0 1 10.625rem;
  }
  .back {
    margin: 10px 0 0 -4px;
  }
  .also {
    display: grid;
    gap: 10px;
    line-height: 1.5;
  }
  .side {
    position: sticky;
    top: 76px;
  }
  @media (max-width: 67.5em) {
    .side {
      position: static;
      order: -1;
    }
  }
  @media (max-width: 32.5em) {
    dl > div {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media print {
    .side,
    .head {
      display: none;
    }
    .cols {
      display: block;
    }
    .sheetp {
      padding: 0;
      box-shadow: none;
      background: none;
      color: #000;
      font-size: 11pt;
    }
    dl > div {
      padding: 5px 0;
      border-color: #ccc;
      break-inside: avoid;
    }
    dt {
      color: #444;
    }
  }
</style>
