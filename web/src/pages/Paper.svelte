<script lang="ts">
  // A paper as a paper: to read, to change while it is a draft, to hand
  // over, and to say yes to.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, day, Doing, fileURL, first, go, list, t, talk, tell, titled, when, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Paper } from "../api.ts";
  import Glance from "../parts/Glance.svelte";
  import Letterhead from "../parts/Letterhead.svelte";
  import PaperGone from "../parts/PaperGone.svelte";
  import { papers, part } from "../words.ts";
  import { cents } from "../parts/number.ts";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const paper = data(() => api.getPaper({ id }), ["papers"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const p = $derived(paper.value);
  titled(() => p?.title);
  const who = $derived(staff.value?.people.find((x) => x.id === p?.person));
  const mine = $derived(p?.person === me.more.id), hr = $derived(!!me.more.hr);
  const name = $derived(who?.name ?? ""), contract = $derived(p?.kind === "contract" || p?.kind === "change");
  const reference = $derived(p?.kind === "reference");
  // What the draft leaves room for is entered right beside it, and it fills in by itself.
  const lacks = $derived(p?.lacks ?? []);
  type Field = { key: string; label: string; date?: boolean; hint?: string };
  const asks: Record<string, Field[]> = {
    title: [{ key: "title", label: t("Als was?", "As what?"), hint: t("Bäckerin", "Baker") }],
    address: [{ key: "street", label: t("Straße und Nummer", "Street and number") }, { key: "town", label: t("Postleitzahl und Ort", "Postcode and town") }],
    pay: [{ key: "pay", label: t("Gehalt im Monat, brutto", "Pay a month, gross") }],
    until: [{ key: "until", label: t("Letzter Tag der Ausbildung", "Last day of the apprenticeship"), date: true }],
    company: [{ key: "company", label: t("Name der Firma", "Name of the company") }],
    companyAddress: [{ key: "ownStreet", label: t("Straße und Nummer der Firma", "The company's street and number") }, { key: "ownTown", label: t("Postleitzahl und Ort der Firma", "The company's postcode and town") }],
  };
  let filled = $state<Record<string, string>>({});
  const fill = () =>
    doing.do(async () => {
      const v = (k: string) => filled[k]?.trim() || undefined, person = p!.person;
      if (v("company") || v("ownStreet") || v("ownTown")) await api.keepRules({ company: v("company"), street: v("ownStreet"), town: v("ownTown") });
      if (v("pay") || v("until")) await api.setTerms({ person, since: (await api.getPerson({ person })).person.start, pay: v("pay") ? cents(v("pay")!) : undefined, payPer: v("pay") ? "month" : undefined, until: v("until") });
      if (v("title") || v("street") || v("town")) await api.changePerson({ id: person, title: v("title"), street: v("street"), town: v("town") });
      filled = {};
      await paper.again();
    }, true);
  // Where the lines are is shown in the words themselves.
  const gapped = (el: HTMLElement) => {
    void p?.words;
    if (!("highlights" in CSS)) return;
    const all: Range[] = [], walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n && lacks.length; n = walk.nextNode())
      for (const m of (n.nodeValue ?? "").matchAll(/_{5,}/g)) {
        const r = new Range();
        r.setStart(n, m.index);
        r.setEnd(n, m.index + m[0].length);
        all.push(r);
      }
    CSS.highlights.set("gap", new Highlight(...all));
    return () => void CSS.highlights.delete("gap");
  };
  // Who leads them knows what a reference still lacks: whether they were asked stands in the file.
  const asking = data(async () => (hr && reference && p?.state === "draft" ? await api.getPerson({ person: p.person }) : undefined), ["steps", "papers", "people"]);
  const open = $derived((asking.value?.steps ?? []).filter((s) => s.plan === "reference" && !s.done)), lead = $derived(asking.value?.person.lead && asking.value.person.lead !== me.more.id ? first(asking.value.leadName ?? "") : "");
  const ask = () => doing.do(async () => (tell((await api.draftReference({ person: p!.person, ask: true })).says ?? "", { undo: true }), asking.again()), true);
  let away = $state(false), back = $state(false);
  let editing = $state(false), words = $state(""), title = $state("");
  const doing = new Doing();
  const write = () => ((words = p!.words ?? ""), (title = p!.title), (editing = true));
  const save = () => doing.do(async () => (paper.set(await api.keepPaper({ id, title, words })), (editing = false), tell(t("Gespeichert.", "Saved."), { undo: true })), true);
  const run = (f: () => Promise<Paper>, says: string) => doing.do(async () => (await f(), tell(says), paper.again()), true);
  const again = () => doing.do(async () => go("/papers/" + (await api.draftContract({ person: p!.person, kind: p!.kind })).id, true), true);
  // To an authority: online where the state has a form, or by post.
  let post = $state(false);
  const to = (office: string) => doing.do(async () => (await api.draftFamilyLetter({ person: p!.person, which: "authority", office }), await paper.again()), true);
  const withdraw = () => doing.do(async () => (tell((await api.withdrawPaper({ id })).says), (back = false), paper.again()), true);
  const how = (way: string, by: string) =>
    way === "paper" ? t(`Von Hand unterschrieben, eingetragen ${when(p!.agreed!)} von ${by}.`, `Signed by hand, entered ${when(p!.agreed!)} by ${by}.`)
    : way === "link" ? t(`Zugestimmt ${when(p!.agreed!)} über den Link, der an ${by} ging.`, `Agreed ${when(p!.agreed!)} over the link sent to ${by}.`)
    : t(`Zugestimmt ${when(p!.agreed!)}, angemeldet als ${by}.`, `Agreed ${when(p!.agreed!)}, signed in as ${by}.`);
  const says = $derived(
    !p ? "" : p.state === "draft" ? (p.words ? t("Entwurf", "Draft") : "") : p.state === "sent" ? t(`Geschickt ${day(p.sent!)}`, `Sent ${day(p.sent!)}`) : p.state === "withdrawn" ? t(`Zurückgezogen ${day(p.proof?.back || p.sent!)}`, `Taken back ${day(p.proof?.back || p.sent!)}`) : contract ? t(`Gilt seit ${day(p.agreed || p.made)}`, `Holds since ${day(p.agreed || p.made)}`) : t(`Vom ${day(p.sent || p.made)}`, `From ${day(p.sent || p.made)}`),
  );
</script>

{#snippet glance()}{#if p?.facts?.length}<section class="card"><h2 class="ct"><Icon name="check" />{t("Das steht drin", "What it says")}</h2><Glance facts={p.facts} /></section>{/if}{/snippet}
{#snippet gone()}<button class="b l" disabled={doing.now} onclick={() => run(() => api.sendPaper({ id }), t("Abgehakt. Danke.", "Ticked off. Thank you."))}>{t("Ist abgeschickt", "It is sent")}</button>{/snippet}

<div class="page">
  {#if paper.fault}<Lost fault={paper.fault} again={paper.again} to="/people" all={t("Zu den Menschen", "To the people")} />
  {:else if !p}<div class="wait tall"></div>
  {:else}
    <header class="head">
      <p class="eyebrow">{#if name}<a class="lk" href={mine && !hr ? "/me" : `/people/${p.person}`}>{mine ? t("Meine Akte", "My file") : name}</a>,{" "}{/if}{t(papers[p.kind]?.de ?? "", papers[p.kind]?.en ?? "")}</p>
      <h1 class="headline">{p.title}</h1>
      <p class="lead">{says}</p>
    </header>
    <div class="cols">
      <article class="sheetp" {@attach gapped}>
        {#if editing}
          <div class="stack">
            <label class="field"><span>{t("Titel", "Title")}</span><input bind:value={title} /></label>
            <label class="field"><span>{t("Text", "Text")}</span><textarea class="long" bind:value={words}></textarea></label>
          </div>
        {:else if p.words}<Letterhead />{#if !p.words.startsWith("# ")}<h2 class="ti">{p.title}</h2>{/if}<Prose text={p.words} />
        {:else if p.file}<p class="mute">{t("Diese Datei wurde abgelegt.", "This file was put here.")}</p>{/if}
      </article>
      <div class="stack side">
        {#if doing.fault}<section class="card"><Fault fault={doing.fault} small /></section>{/if}
        {#if editing}
          <section class="card need"><div class="acts"><button class="b p l" disabled={doing.now} onclick={save}>{t("Speichern", "Save")}</button><button class="b q l" onclick={() => (editing = false)}>{t("Abbrechen", "Cancel")}</button></div></section>
        {:else if p.state === "draft" && hr}
          {#if !lacks.length}{@render glance()}{/if}
          <section class="card need">
            {#if p.kind === "office"}
              {#if p.safety?.online && !post}
                <p class="t-title">{t("Am schnellsten geht es online", "Online is the quickest way")}</p>
                <p class="says">{t("Euer Bundesland nimmt die Mitteilung in einem Formular an. Was es wissen will, steht hier im Brief.", "Your state takes the notice in a form. What it wants to know stands in this letter.")}</p>
                <div class="acts"><a class="b p l" href={p.safety.online} target="_blank" rel="noreferrer">{t("Formular öffnen", "Open the form")}</a>{@render gone()}<button class="b q l" onclick={() => (post = true)}>{t("Lieber per Post", "By post instead")}</button></div>
              {:else if p.safety?.offices?.length}
                <p class="t-title">{t("Welches Amt ist für euch zuständig?", "Which office looks after you?")}</p>
                <p class="says">{t("Drück auf das Amt für euren Ort, dann steht die Anschrift im Brief.", "Press the office for your town, and its address goes into the letter.")}</p>
                <div class="rows">{#each p.safety.offices as o (o.name)}<button class="row" disabled={doing.now} onclick={() => to(o.name)}><span class="mid"><b>{o.name}</b><small>{o.for}</small></span><Icon name="arrow" size={14} /></button>{/each}</div>
              {:else}
                <p class="t-title">{t("Drucken und abschicken", "Print it and send it")}</p>
                <p class="says">{t("Die Anschrift der Behörde steht schon im Brief. Schick ihn heute noch los.", "The authority's address stands in the letter already. Send it off today.")}</p>
                <div class="acts"><button class="b p l" onclick={() => print()}>{t("Drucken", "Print")}</button>{@render gone()}</div>
              {/if}
            {:else if p.says}
              <p class="t-title">{t("Erst neu schreiben", "Write it anew first")}</p>
              <p class="says">{p.says}</p>
              <div class="acts"><button class="b p l" disabled={doing.now} onclick={again}>{t("Neu schreiben", "Write it anew")}</button></div>
            {:else if lacks.length}
              <p class="t-title">{t("Etwas fehlt noch", "Something is still missing")}</p>
              <p class="says">{t("Im Vertrag ist dafür Platz gelassen. Trag es hier ein, dann steht es gleich darin.", "The contract leaves room for it. Enter it here and it stands in there at once.")}</p>
              <form class="stack" onsubmit={(e) => (e.preventDefault(), fill())}>
                {#each lacks.flatMap((k) => asks[k] ?? []) as f (f.key)}<label class="field"><span>{f.label}</span><input type={f.date ? "date" : "text"} inputmode={f.key === "pay" ? "decimal" : undefined} autocomplete="off" placeholder={f.hint} bind:value={filled[f.key]} /></label>{/each}
                <div class="acts"><button class="b p l" disabled={doing.now || !Object.values(filled).some((x) => x?.trim())}>{t("In den Vertrag", "Into the contract")}</button></div>
              </form>
            {:else if reference && /^\(.*\)$/m.test(p.words ?? "")}
              <p class="t-title">{t("Das Wichtigste fehlt noch", "The main part is still missing")}</p>
              <p class="says">{t(`Was hat ${first(name)} gemacht, und wie gut? Das weiß, wer mit ${first(name)} gearbeitet hat. Es muss wahr und freundlich sein.`, `What did ${first(name)} do, and how well? Whoever worked with ${first(name)} knows. It has to be true and kind.`)}</p>
              {#if open.length}<p class="says">{t(`${lead} ist gefragt. Die Antwort steht danach hier im Entwurf.`, `${lead} is asked. The answer then stands here in the draft.`)}</p>{/if}
              <div class="acts">
                {#if lead && !open.length}<button class="b p l" disabled={doing.now} onclick={ask}><Icon name="mail" size={14} />{t(`${lead} fragen`, `Ask ${lead}`)}</button>{/if}
                <button class="b l" class:p={!lead} onclick={write}><Icon name="write" size={14} />{t("Selbst hineinschreiben", "Write it in yourself")}</button>
              </div>
            {:else}
              <p class="t-title">{reference ? t("Drucken und unterschreiben", "Print and sign") : p.onPaper ? t("Diesen Vertrag unterschreibt ihr von Hand", "You sign this contract by hand") : contract ? t("Bereit zum Schicken", "Ready to send") : t("Soll es raus?", "Shall it go out?")}</p>
              <p class="says">
                {#if reference}{t("Lies es in Ruhe durch. Ein Zeugnis zählt nur auf Papier, von Hand unterschrieben, am besten auf eurem Briefpapier.", "Read it through calmly. A reference only counts on paper, signed by hand, best on your letterhead.")}
                {:else if p.onPaper}{t("Ein Klick genügt hier nicht. Unterschreibt ihn vor dem ersten Tag auf Papier, wer und warum, steht ganz am Ende. Druck ihn für jeden einmal aus.", "A press is not enough here. Sign it on paper before the first day; who signs and why stands at the very end. Print one for each of you.")}
                {:else if contract}{t(`${first(name)} liest ihn hier und stimmt mit einem Klick zu. Für einen Vertrag ohne Ende genügt das.`, `${first(name)} reads it here and agrees with one press. For a contract without an end that is enough.`)}
                {:else}{t(`${first(name)} bekommt eine Mail und liest es hier.`, `${first(name)} gets a mail and reads it here.`)}{/if}
              </p>
              <div class="acts">
                {#if p.onPaper || reference}<a class="b p l" href="/api/papers/{id}.pdf" target="_blank" rel="noreferrer">{t("Drucken", "Print")}</a>
                  <button class="b l" disabled={doing.now} onclick={() => run(() => api.sendPaper({ id }), t("Ist unterwegs.", "On its way."))}>{t(`Vorab an ${first(name)}`, `To ${first(name)} ahead`)}</button>
                {:else}<button class="b p l" disabled={doing.now} onclick={() => run(() => api.sendPaper({ id }), t("Ist unterwegs.", "On its way."))}><Icon name="mail" size={14} />{t(`An ${first(name)} schicken`, `Send to ${first(name)}`)}</button>{/if}
              </div>
            {/if}
          </section>
          {#if lacks.length}{@render glance()}{/if}
          <section class="card"><div class="acts">
            <button class="b l" onclick={write}><Icon name="write" size={14} />{t("Selbst ändern", "Change it yourself")}</button>
            <button class="b l" onclick={() => talk.begin({ ref: `paper/${id}`, label: p!.title })}><Icon name="ai" size={14} />{t("Ändern lassen", "Have it changed")}</button>
          </div></section>
        {:else if p.state === "sent" && mine && contract && !p.onPaper}
          <section class="card need">
            <p class="t-title">{t("Passt das für dich?", "Is that right for you?")}</p>
            <p class="says">{t("Lies in Ruhe. Mit deinem Ja gilt der Vertrag, für beide Seiten. Wenn etwas nicht stimmt, sag vorher Bescheid.", "Take your time to read. With your yes the contract holds, for both sides. If something is wrong, say so first.")}</p>
            <div class="acts"><button class="b p l" disabled={doing.now} onclick={() => run(() => api.agreePaper({ id }), t("Danke. Schön, dass du dabei bist!", "Thank you. Good to have you with us!"))}>{t("Ich stimme zu", "I agree")}</button></div>
          </section>
        {:else if p.state === "sent" && mine && !contract}
          <section class="card need">
            <p class="t-title">{reference ? t("Hast du es auf Papier?", "Do you have it on paper?") : t("Hast du ihn gelesen?", "Have you read it?")}</p>
            <p class="says">{reference ? t("Hier liest du es vorab. Stimmt etwas nicht, sag es, bevor es unterschrieben ist. Hast du das Original in der Hand, sag hier Bescheid.", "Here you read it ahead. If something is wrong, say so before it is signed. Once you have the original in your hand, say so here.") : t("Mit einem Klick bestätigst du, dass du ihn bekommen hast. Er bleibt in deiner Akte.", "One click says that you have got it. It stays in your file.")}</p>
            <div class="acts"><button class="b p l" disabled={doing.now} onclick={() => run(() => api.agreePaper({ id }), t("Danke.", "Thank you."))}>{t("Ja, habe ich", "Yes, I have")}</button></div>
          </section>
        {:else if p.state === "sent" && hr && reference}
          <section class="card need">
            <p class="t-title">{t(`Hat ${first(name)} es auf Papier?`, `Does ${first(name)} have it on paper?`)}</p>
            <p class="says">{t(`${first(name)} kann es hier vorab lesen. Es zählt erst ausgedruckt und von Hand unterschrieben.`, `${first(name)} can read it here ahead. It only counts printed and signed by hand.`)}</p>
            <div class="acts"><button class="b p l" disabled={doing.now} onclick={() => run(() => api.agreePaper({ id }), t("Abgelegt.", "Filed."))}>{t("Ja, übergeben", "Yes, handed over")}</button></div>
          </section>
        {:else if p.state === "sent" && hr && contract}
          <section class="card" class:need={p.onPaper}>
            <p class="t-title">{p.onPaper ? t("Haben alle unterschrieben?", "Has everyone signed?") : t(`Wartet auf ${first(name)}`, `Waiting for ${first(name)}`)}</p>
            <p class="says">{p.onPaper ? t("Alle Unterschriften auf demselben Papier, vor dem ersten Tag. Heb das Original auf.", "All signatures on the same paper, before the first day. Keep the original.") : t("Sobald die Zustimmung da ist, sage ich dir Bescheid.", "I will tell you as soon as the yes is there.")}</p>
            {#if p.onPaper}<div class="acts"><button class="b p l" disabled={doing.now} onclick={() => run(() => api.agreePaper({ id }), t("Abgelegt.", "Filed."))}>{t("Ja, von allen", "Yes, by everyone")}</button></div>{/if}
          </section>
        {:else if p.state === "withdrawn"}
          <section class="card">
            <p class="t-title">{t("Dieses Dokument gilt nicht mehr", "This paper no longer holds")}</p>
            <p class="says">{mine ? t("Wir haben es zurückgezogen. Du musst nichts tun. Kommt ein neues, bekommst du eine Mail.", "We took it back. There is nothing for you to do. If a new one comes, you get a mail.") : t(`${first(name)} weiß Bescheid. Stimmt in der Akte wieder alles, mach einen neuen Entwurf.`, `${first(name)} knows. Once the file is right again, make a new draft.`)}</p>
            {#if hr && !mine}<div class="acts"><a class="b l" href="/people/{p.person}">{t("Zur Akte", "To the file")}</a></div>{/if}
          </section>
        {:else if contract && p.state === "agreed"}
          <section class="card"><p class="done"><Icon name="check" size={16} />{t("Alle sind sich einig. Der Vertrag gilt.", "Everyone agrees. The contract holds.")}</p>
            {#if p.proof?.way}<p class="says small gap">{how(p.proof.way, p.proof.by ?? "")}</p>{/if}
            {#if hr && p.proof?.sum}<details class="gap"><summary>{t("Nachweis", "Proof")}</summary><p class="says small">{#each p.proof.sent ?? [] as s (s.at)}{t(`Geschickt an ${s.to}, ${when(s.at)}.`, `Sent to ${s.to}, ${when(s.at)}.`)}{" "}{/each}{t("Fingerabdruck des Textes, dem zugestimmt wurde (SHA-256):", "Fingerprint of the words that were agreed to (SHA-256):")} <code>{p.proof.sum}</code></p></details>{/if}</section>
        {/if}
        <section class="card"><div class="acts">
          {#if p.words}<a class="b l" class:p={p.kind === "certificate"} href="/api/papers/{id}.pdf" target="_blank" rel="noreferrer">{t("Als PDF öffnen und drucken", "Open as PDF and print")}</a>{/if}
          {#if p.file}<a class="b l" href={fileURL(+p.file)} target="_blank" rel="noreferrer"><Icon name="open" size={14} />{t("Datei öffnen", "Open the file")}</a>{/if}
          {#if hr && p.state === "sent" && p.kind !== "office"}<button class="b q l" onclick={() => (back = true)}>{t("Zurückziehen", "Take it back")}</button>{/if}
          {#if hr && (p.state === "draft" || p.state === "withdrawn" || !contract)}<button class="b q l" onclick={() => (away = true)}>{t("Löschen", "Delete")}</button>{/if}
        </div>
        {#if hr && !p.seen}<p class="says small gap">{t(`${first(name)} sieht dieses Dokument nicht.`, `${first(name)} does not see this paper.`)}</p>{/if}</section>
      </div>
    </div>
  {/if}
</div>

{#if back && p}
  <Sheet title={t(`„${p.title}“ zurückziehen?`, `Take back “${p.title}”?`)} onclose={() => (back = false)}>
    <p class="says">{contract ? t(`${first(name)} kann dann nicht mehr zustimmen und bekommt eine kurze Mail. Ein Angebot bindet euch, bis ${first(name)} antworten konnte. Sprich am besten noch heute selbst mit ${first(name)}.`, `${first(name)} can then no longer agree to it and gets a short mail. An offer binds you until ${first(name)} could answer. Best talk to ${first(name)} yourself today.`)
      : p.kind === "raise" ? t(`${first(name)} bekommt eine kurze Mail. Mehr Gehalt, das schriftlich zugesagt ist, muss ${first(name)} nicht wieder hergeben. Sprich am besten noch heute selbst mit ${first(name)}.`, `${first(name)} gets a short mail. ${first(name)} does not have to give up more pay that was promised in writing. Best talk to ${first(name)} yourself today.`)
      : t(`${first(name)} bekommt eine kurze Mail, dass es nicht mehr gilt.`, `${first(name)} gets a short mail that it no longer holds.`)}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {#snippet foot()}<button class="b p l" disabled={doing.now} onclick={withdraw}>{t("Zurückziehen", "Take it back")}</button><button class="b q l" onclick={() => (back = false)}>{t("So lassen", "Leave it")}</button>{/snippet}
  </Sheet>
{/if}
{#if away && p}<PaperGone paper={p} onclose={() => (away = false)} ondone={() => go(mine ? "/me" : `/people/${p.person}`, true)} />{/if}

<style>
  /* Lines in a draft are gaps: what still has to be said. */
  :global(::highlight(gap)) {
    background-color: light-dark(#ffe3c4, #5c3a12);
  }
  .tall {
    height: 620px;
  }
  .sheetp {
    min-width: 0;
    padding: clamp(24px, 6cqi, 72px);
    border-radius: var(--r-card);
    background: light-dark(#fff, var(--surface));
    box-shadow: var(--shadow-lg);
    font-size: 0.9375rem;
    line-height: 1.65;
    overflow-wrap: anywhere;
  }
  .sheetp :global(p + p) {
    margin-top: 0.9em;
  }
  .sheetp :global(:is(ul, ol)) {
    margin: 0.7em 0;
    padding-left: 1.3em;
    list-style: disc;
  }
  .ti {
    margin-bottom: 1em;
    font-size: var(--t-title);
    font-weight: 600;
  }
  .long {
    min-height: 60vh;
    font-size: var(--t-body);
  }
  .side .mid {
    display: grid;
    gap: 2px;
  }
  .side .mid small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .side {
    position: sticky;
    top: 76px;
  }
  .side .says {
    margin: 8px 0 16px;
  }
  .side .gap {
    margin: 14px 0 0;
  }
  .done {
    display: flex;
    align-items: center;
    gap: 10px;
    font-weight: 500;
  }
  .done :global(svg) {
    color: var(--ok);
  }
  @media (max-width: 67.5em) {
    .side {
      position: static;
      order: -1;
    }
  }
  @media print {
    .side,
    .head {
      display: none;
    }
    .sheetp {
      padding: 0;
      box-shadow: none;
      background: none;
      color: #000;
    }
    .cols {
      display: block;
    }
  }
</style>
