<script lang="ts">
  // One application. What the job needs stands beside the applicant's own
  // words, and pressing a point shows where they said it. A person decides.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { ago, at, call, data, day, Doing, fileURL, first, go, t, talk, tell, titled, when, type Me, type Proposal as P } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import ForgetSheet from "../parts/ForgetSheet.svelte";
  import HireSheet from "../parts/HireSheet.svelte";
  import MeetCard from "../parts/MeetCard.svelte";
  import MeetSheet from "../parts/MeetSheet.svelte";
  import TakeSheet from "../parts/TakeSheet.svelte";
  import { moment } from "../parts/meet.ts";
  import { longDay, part, quoted } from "../words.ts";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const one = data(() => api.getApplicant({ id }), ["applicants", "remarks", "meets"]);
  const made = data(async () => (await call<{ proposals: P[] }>("listProposals", { ref: `applicant/${id}` })).proposals.filter((p) => !p.talk), ["proposal"]);
  const jobs = data(() => api.listJobs({}), ["jobs"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const a = $derived(one.value), job = $derived(jobs.value?.jobs.find((j) => j.id === a?.job));
  titled(() => a?.name);
  const texts = $derived([{ from: "letter", name: t("Das Anschreiben", "The letter"), text: a?.words ?? "", id: "", unsure: !!a?.unsure, eye: false, closed: "" }, ...(a?.files ?? []).map((f) => ({ from: f.name, name: f.name, text: f.text ?? "", id: f.id ?? "", unsure: !!f.unsure, eye: !!f.byEye, closed: f.closed ?? "" }))].filter((x) => x.text || x.id));
  /** Files nobody could read: what they say about the job is not known. */
  const unread = $derived(texts.filter((x) => x.closed));
  const cannot: Record<string, string> = {
    locked: t("Die Datei ist mit einem Kennwort geschützt, deshalb konnte ich sie nicht lesen.", "The file is locked with a password, so I could not read it."),
    broken: t("Die Datei lässt sich nicht öffnen, vielleicht kam sie beschädigt an.", "The file does not open, perhaps it was damaged on the way."),
    big: t("Die Datei ist zu groß, um sie hier zu lesen. Öffne das Original.", "The file is too big to be read here. Open the original."),
    picture: t("Das ist ein Bild, und euer KI-Modell konnte es nicht lesen. Öffne das Original.", "This is a picture, and your AI model could not read it. Open the original."),
  };
  let lit = $state("");
  const met = $derived(a?.read.filter((r) => r.quote) ?? []), open = $derived(a?.read.filter((r) => !r.quote) ?? []);
  /** The text cut at every quote, so each can be lit where it stands. */
  function cut(text: string) {
    const at = met.map((r) => ({ q: r.quote!, i: text.indexOf(r.quote!) })).filter((x) => x.i >= 0).sort((x, y) => x.i - y.i);
    const out: { s: string; q?: string }[] = [];
    let n = 0;
    for (const x of at) if (x.i >= n) out.push({ s: text.slice(n, x.i) }, { s: x.q, q: x.q }), (n = x.i + x.q.length);
    return [...out, { s: text.slice(n) }];
  }
  function show(q: string) {
    lit = q;
    document.querySelector(`[data-q="${CSS.escape(q)}"]`)?.scrollIntoView({ block: "center", behavior: "smooth" });
  }
  type What = "talk" | "off" | "no" | "offer" | "hire" | "mail" | "delete" | "take" | "contact";
  let what = $state<What | undefined>(at.query.get("meet") ? "talk" : undefined), subject = $state(""), words = $state(""), note = $state(""), why = $state(""), send = $state(true);
  const doing = new Doing();
  const title = $derived((job?.title ?? "").split("(")[0]!.trim());
  /** The date that still lies ahead, and whether anything about it is open. */
  const m = $derived(a?.stage === "talk" ? a.meet : undefined), set = $derived(m?.state === "set" && !m.over ? m : undefined);
  function begin(w: What) {
    if (!a) return;
    doing.fault = undefined;
    what = w;
    send = !!a.mail;
    const hi = t(`Hallo ${a.name},`, `Hello ${a.name},`), bye = t(`Viele Grüße\n${me.person.name}`, `Best regards\n${me.person.name}`);
    if (w === "off") {
      subject = t("Unser Termin fällt leider aus", "Our date is off, sadly");
      words = `${t(`Hallo ${first(a.name)},`, `Hello ${first(a.name)},`)}\n\n${t("unser Gespräch kann leider nicht stattfinden. Das tut uns leid. Wir melden uns bei dir, wie es weitergeht.", "sadly our interview cannot take place. We are sorry. We will be in touch on how it goes on.")}\n\n${bye}`;
    } else if (w === "no") {
      subject = t(`Deine Bewerbung als ${title}`, `Your application as ${title}`);
      words = `${hi}\n\n${t(`danke für deine Bewerbung und die Zeit, die du dir dafür genommen hast. Wir haben uns für jemand anderen entschieden.\n\nWir wünschen dir, dass du bald etwas findest, das gut zu dir passt.`, `thank you for applying and for the time you took. We have decided on someone else.\n\nWe hope you soon find something that suits you well.`)}\n\n${bye}`;
    } else if (w === "offer") {
      subject = t(`Wir möchten mit dir arbeiten`, `We would like to work with you`);
      words = `${hi}\n\n${t(`das Gespräch mit dir war schön, und wir möchten dir die Stelle als ${title} anbieten.\n\nHast du noch Fragen? Sonst sag uns einfach Bescheid, dann schicken wir dir den Vertrag.`, `it was good to talk to you, and we would like to offer you the job as ${title}.\n\nDo you have questions? Otherwise just tell us and we send you the contract.`)}\n\n${bye}`;
    } else (subject = t(`Deine Bewerbung als ${title}`, `Your application as ${title}`)), (words = `${hi}\n\n\n\n${bye}`);
  }
  /** Asks for a file again that nobody here can open. */
  function again(name: string, closed: string) {
    begin("mail");
    const ask = closed === "locked"
      ? t(`danke für deine Bewerbung. Die Datei „${name}“ ist mit einem Kennwort geschützt, wir können sie nicht öffnen. Schickst du sie uns bitte noch einmal ohne?`, `thank you for applying. The file “${name}” is locked with a password and we cannot open it. Could you send it again without one?`)
      : t(`danke für deine Bewerbung. Die Datei „${name}“ lässt sich bei uns leider nicht öffnen. Schickst du sie uns bitte noch einmal, am besten als PDF?`, `thank you for applying. Sadly the file “${name}” does not open here. Could you send it again, best as a PDF?`);
    words = words.replace("\n\n\n\n", `\n\n${ask}\n\n`);
  }
  const finish = () =>
    doing.do(async () => {
      // A no by mail is one step: a date that is set goes with it, so their calendar clears too.
      const no = what === "no" && send;
      if (what === "off" || (what === "no" && set && !send)) await api.cancelInterview({ id, ...(send ? { subject, words } : { told: true }) });
      else if (send) await api.mailApplicant({ id, subject, words, ...(no ? { no, why: why.trim() || undefined } : {}) });
      if (what !== "mail" && what !== "off" && !no) await api.moveApplicant({ id, stage: what!, why: why.trim() || undefined });
      tell(send ? t("Die Mail ist unterwegs.", "The mail is on its way.") : t("Eingetragen.", "Entered."));
      what = undefined;
      why = "";
      one.again();
    }, true);
  /** A link from the start page opens the times at once; closed, they stay closed. */
  const shut = () => ((what = undefined), at.query.get("meet") && go(`/applicants/${id}`, true));
  const keep = () => doing.do(async () => (await api.noteApplicant({ id, words: note.trim() }), (note = ""), one.again()));
  const next = $derived.by((): [What, string] | undefined => {
    if (a?.stage === "new" || (a?.stage === "talk" && !m && !a.talkAt)) return ["talk", t("Kennenlernen", "Meet them")];
    if (a?.stage === "talk") return !m || m.over ? ["offer", t("Stelle anbieten", "Offer the job")] : undefined;
    return a?.stage === "offer" ? ["hire", t("Einstellen", "Hire")] : undefined;
  });
  const said = $derived(a?.wrote ? a.said?.findLast((s) => s.by === "applicant" && s.mail) : undefined);
  /** Said where nobody could check that something is really from them. */
  const doubt = (how: string) =>
    how === "form"
      ? t(`Das kam über das Formular. Wer es abgeschickt hat, konnte niemand prüfen. Passt etwas nicht zusammen, frag nach: ${a?.mail}.`, `This came over the form. Nobody could check who sent it. If something does not fit, ask: ${a?.mail}.`)
      : t(`Der Mailserver konnte nicht bestätigen, dass diese Mail wirklich von ${a?.mail} kommt. Geht es um etwas Wichtiges, frag kurz nach.`, `The mail server could not confirm that this mail is really from ${a?.mail}. If it is about something important, ask back.`);
  const seen = () => doing.do(async () => (await api.moveApplicant({ id, stage: a!.stage }), one.again()));
  let way = $state({ name: "", mail: "", phone: "" });
  const contact = () => ((way = { name: a!.name, mail: a!.mail, phone: a!.phone ?? "" }), (doing.fault = undefined), (what = "contact"));
  /** The new address is kept, and the mail that did not arrive is ready to go once more. */
  const reach = () =>
    doing.do(async () => {
      const lost = a!.lost, moved = way.mail.trim() !== a!.mail, last = a!.said?.findLast((s) => s.mail && s.by !== "applicant")?.words;
      await api.changeApplicant({ id, name: way.name, mail: way.mail, phone: way.phone });
      what = undefined;
      await one.again();
      if (!lost || !moved || !way.mail.trim()) return;
      if (m && !m.over) return begin("talk"); // their link belonged to the old address
      begin("mail");
      if (last) [subject, words] = [last.split("\n\n")[0]!, last.split("\n\n").slice(1).join("\n\n")];
    }, true);
  const other = $derived(jobs.value?.jobs.filter((j) => j.id !== a?.job && j.state === "open" && j.stages) ?? []);
  const to = (j: { id: string; title: string }) => doing.do(async () => (await api.moveApplicant({ id, stage: a!.stage, job: j.id }), tell(t(`Steht jetzt bei ${j.title}.`, `Stands with ${j.title} now.`), { undo: true }), one.again()));
</script>

<div class="page">
  {#if one.fault}<Lost fault={one.fault} again={one.again} to="/jobs" all={t("Zu den Bewerbungen", "To hiring")} />
  {:else if !a}<div class="wait tall"></div>
  {:else}
    <header class="head me">
      <Avatar name={a.name} size={76} />
      <div class="mid">
        <p class="eyebrow"><a class="lk" href="/jobs/{a.job}">{job?.title ?? t("Zur Stelle", "To the job")}</a></p>
        <h1 class="headline">{a.name}</h1>
        <p class="lead">
          {#if m?.state === "set"}{m.kind === "trial" ? t("Probearbeiten", "Trial day") : t("Gespräch", "Interview")}: {moment(m.at!, m.zone)}.
          {:else if a.stage === "talk" && a.talkAt}{t(`Gespräch ${when(a.talkAt)}.`, `Interview ${when(a.talkAt)}.`)}
          {:else if a.stage === "no"}{t(`Absage ${day(a.moved)}.`, `Turned down ${day(a.moved)}.`)}{#if a.goneOn}{" "}{t(`Alles darüber wird am ${longDay(a.goneOn)} gelöscht.`, `Everything about it is deleted on ${longDay(a.goneOn)}.`)}{/if}
          {:else if a.stage === "hired"}{t("Gehört jetzt zum Team.", "Is one of the team now.")}
          {:else}{t(`Beworben ${ago(a.came)}.`, `Applied ${ago(a.came)}.`)}{/if}
        </p>
      </div>
      <div class="acts">
        {#if a.stage === "hired" && a.person}<a class="b p l" href="/people/{a.person}">{t("Akte öffnen", "Open the file")}</a>
        {:else if a.stage !== "no" && a.stage !== "hired"}
          {#if next}<button class="b p l" onclick={() => begin(next[0])}>{next[1]}</button>{/if}
          <button class="b l" onclick={() => begin("no")}>{t("Absagen", "Turn down")}</button>
        {/if}
        <Menu label={t("Mehr", "More")} class="b l round" items={[
          ...(a.mail ? [{ label: t("Etwas schreiben", "Write something"), press: () => begin("mail") }] : []),
          ...((m && next?.[0] !== "talk" && m.over) || a.stage === "offer" ? [{ label: t("Noch einmal treffen", "Meet once more"), press: () => begin("talk") }] : []),
          ...(a.stage === "talk" && next?.[0] !== "offer" ? [{ label: t("Stelle anbieten", "Offer the job"), press: () => begin("offer") }] : []),
          ...(a.stage !== "new" && a.stage !== "hired" && !set ? [{ label: t("Zurück zu neu", "Back to new"), press: () => void doing.do(async () => (await api.moveApplicant({ id, stage: "new" }), one.again())) }] : []),
          { label: t("Einstellen", "Hire"), press: () => begin("hire") },
          { label: t("Kontakt ändern", "Change contact details"), press: contact },
          ...(a.stage === "hired" ? [] : other.map((j) => ({ label: t(`Passt besser zu ${j.title.split("(")[0]!.trim()}`, `Fits ${j.title.split("(")[0]!.trim()} better`), press: () => void to(j) }))),
          "-" as const,
          { label: t("Kopie von allem mitgeben", "Hand over a copy of everything"), press: () => (what = "take") },
          { label: t("Auf Wunsch löschen", "Delete on request"), bad: true, hint: t("Sofort und für immer", "At once and for good"), press: () => (what = "delete") },
        ]}><Icon name="dots" size={16} /></Menu>
      </div>
    </header>

    {#if a.lost}
      <section class="card need">
        <h2 class="ct"><Icon name="mail" />{t(`Die Mail an ${first(a.name)} kam nicht an`, `The mail to ${first(a.name)} did not arrive`)}<span class="end">{ago(a.lost)}</span></h2>
        <p class="letter">{t(`Unter ${a.mail} nimmt niemand Post an. Oft ist es ein Tippfehler, die richtige Adresse steht meist im Lebenslauf.`, `Nobody takes mail at ${a.mail}. Often it is a typo, the right address is usually in the CV.`)}</p>
        <div class="acts gap"><button class="b p l" onclick={contact}>{t("Adresse ändern", "Change the address")}</button>{#if a.phone}<a class="b l" href="tel:{a.phone}">{t("Anrufen", "Call")}</a>{/if}<button class="b l" disabled={doing.now} onclick={seen}>{t("Erledigt", "Done")}</button></div>
      </section>
    {/if}

    {#if said}
      <section class="card need">
        <h2 class="ct"><Icon name="mail" />{said.unsure === "form" ? t(`${first(a.name)} hat etwas nachgereicht`, `${first(a.name)} has sent something more`) : t(`${first(a.name)} hat geantwortet`, `${first(a.name)} has answered`)}<span class="end">{ago(a.wrote!)}</span></h2>
        <p class="letter">{said.words}</p>
        {#if said.unsure}<p class="mute gap">{doubt(said.unsure)}</p>{/if}
        <div class="acts gap">{#if !made.value?.length}<button class="b p l" onclick={() => begin("mail")}>{t("Antworten", "Answer")}</button>{/if}<button class="b l" disabled={doing.now} onclick={seen}>{t("Gelesen", "I have read it")}</button></div>
      </section>
    {/if}

    {#each made.value ?? [] as p (p.id)}<section class="card ready"><Proposal p={said ? { ...p, why: p.why?.split("\n\n").filter((x) => !x.startsWith(">")).join("\n\n") } : p} again={() => (made.again(), one.again())} /></section>{/each}

    {#if m}<MeetCard {a} {m} again={one.again} onnew={() => begin("talk")} onoff={() => begin("off")} />{/if}

    <div class="cols">
      <div class="stack">
        {#each texts as x (x.from)}
          <section class="card">
            <h2 class="ct"><Icon name={x.from === "letter" ? "mail" : "clip"} />{x.name}{#if x.id}<a class="lk end" href={fileURL(+x.id)} target="_blank" rel="noreferrer">{t("Original", "Original")}</a>{/if}</h2>
            {#if x.unsure}<p class="mute small first">{x.id ? t("Das kam später dazu. Wer es geschickt hat, konnte niemand prüfen.", "This came later. Nobody could check who sent it.") : doubt("mail")}</p>{/if}
            {#if x.eye}<p class="mute small first">{t("Vom Bild abgelesen. Im Zweifel gilt das Original.", "Read off the picture. If in doubt, the original counts.")}</p>{/if}
            {#if x.text}<p class="letter">{#each cut(x.text) as s, i (i)}{#if s.q}<mark data-q={s.q} class:lit={lit === s.q}>{s.s}</mark>{:else}{s.s}{/if}{/each}</p>
            {:else}<p class="mute">{cannot[x.closed] ?? t("In dieser Datei steht kein Text, den ich lesen kann. Öffne das Original.", "There is no text in this file that I can read. Open the original.")}</p>
              {#if a.mail && (x.closed === "locked" || x.closed === "broken")}<div class="acts gap"><button class="b" onclick={() => again(x.name, x.closed)}><Icon name="mail" size={13} />{x.closed === "locked" ? t("Ohne Kennwort erbitten", "Ask for it without a password") : t("Noch einmal erbitten", "Ask for it again")}</button></div>{/if}{/if}
          </section>
        {/each}
        {#if a.said?.some((s) => s !== said)}
          <section class="card">
            <h2 class="ct"><Icon name="chat" />{t("Notizen und Mails", "Notes and mails")}</h2>
            <ul class="said">{#each a.said.filter((s) => s !== said) as s (s.id)}<li><Icon name={s.mail ? "mail" : "write"} size={14} /><div><p class="pre">{s.words}</p><small>{s.by === "applicant" ? a.name : (staff.value?.people.find((p) => p.id === s.by)?.name ?? "")}, {when(s.at)}{#if s.unsure}, {t("Absender nicht bestätigt", "sender not confirmed")}{/if}</small></div></li>{/each}</ul>
          </section>
        {/if}
      </div>
      <div class="stack">
        <section class="card">
          <h2 class="ct"><Icon name="ai" />{t("Was die Stelle braucht", "What the job needs")}</h2>
          {#if a.read.length}<ul class="needs">
            {#each met as r (r.need)}<li><button onclick={() => show(r.quote!)}><b>{r.need}</b><span>{r.other ? t("Dazu steht nur: ", "It only says: ") : ""}{quoted(r.quote!)}</span></button></li>{/each}
            {#each open as r (r.need)}<li class="ask"><b>{r.need}</b><span>{unread.length ? t("In dem, was ich lesen konnte, steht dazu nichts.", "Nothing is said about it in what I could read.") : t("Dazu steht nichts da. Eine gute Frage fürs Gespräch.", "Nothing is said about it. A good question for the interview.")}</span></li>{/each}
          </ul>{/if}
          {#if a.read.length && unread.length}<p class="says small">{t(`Nicht gelesen: ${unread.map((x) => x.name).join(", ")}. Schaut selbst hinein, bevor ihr entscheidet.`, `Not read: ${unread.map((x) => x.name).join(", ")}. Please look into it yourselves before you decide.`)}</p>{/if}
          {#if a.read.length}<p class="mute small">{t("Ich zitiere nur, was dasteht. Ob jemand passt, entscheidet ihr.", "I only quote what is there. Whether someone fits is yours to decide.")}</p>
          {:else if job && !job.needs.length}<p class="mute first">{t("Dafür habt ihr nichts festgelegt. Lest selbst, ob es passt.", "You have not said what it needs. Read for yourself whether it fits.")}</p>
          {:else if !me.model || a.unread === "no-model"}<p class="mute first">{t("Ich vergleiche beides, sobald ein KI-Modell verbunden ist.", "I compare the two once an AI model is connected.")}</p>
          {:else if a.unread === "no-words"}<p class="mute first">{t("Hier steht kein Text, den ich lesen kann. Schaut es euch bitte selbst an.", "There is no text here that I can read. Please look at it yourselves.")}</p>
          {:else if a.unread}
            <p class="first">{a.unread === "later" ? t("Das KI-Modell antwortet gerade nicht. Von der Bewerbung fehlt nichts, ihr könnt sie schon lesen. Ich versuche es jede Stunde wieder.", "The AI model does not answer right now. Nothing of the application is missing, you can read it already. I try again every hour.") : t("Das KI-Modell kommt mit dieser Bewerbung nicht zurecht, deshalb steht hier nichts. Von ihr fehlt nichts, lest sie bitte selbst.", "The AI model cannot cope with this application, so there is nothing here. Nothing of it is missing, please read it yourselves.")}</p>
            {#if a.unread === "refused"}<p class="mute small">{t("Ist das bei jeder so, braucht die App ein anderes KI-Modell. Das wählt, wer eure IT betreut.", "If it is the same with every one, the app needs another AI model. Whoever looks after your IT picks it.")}</p>{/if}
          {:else}<p class="mute first">{t("Ich lese die Bewerbung gerade.", "I am reading the application.")}</p>{/if}
          <div class="acts">{#if a.unread === "later" || a.unread === "refused"}<button class="b p" disabled={doing.now} onclick={() => doing.do(() => api.readApplicant({ id }))}>{t("Noch einmal lesen", "Read it again")}</button>{/if}<button class="b" onclick={() => talk.begin({ ref: `applicant/${id}`, label: a!.name }, t("Welche Fragen passen ins Gespräch?", "What should we ask in the interview?"))}><Icon name="ai" size={13} />{t("Fragen fürs Gespräch", "Questions for the interview")}</button></div>
        </section>
        <section class="card">
          <h2 class="ct"><Icon name="user" />{t("Erreichbar", "How to reach them")}</h2>
          {#if a.mail}<p class="way"><a class="lk" href="mailto:{a.mail}">{a.mail}</a></p>{/if}
          {#if a.phone}<p class="way"><a class="lk" href="tel:{a.phone}">{a.phone}</a></p>{/if}
          <form class="note" onsubmit={(e) => (e.preventDefault(), keep())}><input class="in" bind:value={note} placeholder={t("Notiz dazu", "A note on it")} aria-label={t("Notiz dazu", "A note on it")} /><button class="b" disabled={!note.trim() || doing.now}>{t("Merken", "Keep")}</button></form>
          <p class="mute small">{t("Wer sich bewirbt, darf lesen, was hier steht.", "Whoever applies may read what stands here.")}</p>
        </section>
      </div>
    </div>
  {/if}
</div>

{#if what === "hire" && a}<HireSheet applicant={a} {title} team={job?.team} lead={job?.lead} people={staff.value?.people.filter((p) => p.stage === "here") ?? []} onclose={() => (what = undefined)} />
{:else if what === "talk" && a}{#if jobs.value && staff.value}<MeetSheet {me} {a} lead={staff.value.people.find((p) => p.id === job?.lead)} onclose={shut} ondone={one.again} />{/if}
{:else if what === "delete" && a}<ForgetSheet applicant={id} mailbox={a.address} onclose={() => (what = undefined)} ondone={() => go("/jobs/" + a!.job)} />
{:else if what === "take" && a}<TakeSheet applicant={id} mine={false} left onclose={() => (what = undefined)} />
{:else if what === "contact" && a}
  <Sheet title={t(`So erreichen wir ${first(a.name)}`, `How we reach ${first(a.name)}`)} onclose={() => (what = undefined)}>
    <form class="stack" id="contact" onsubmit={(e) => (e.preventDefault(), reach())}>
      <label class="field"><span>{t("Name", "Name")}</span><input bind:value={way.name} required /></label>
      <label class="field"><span>{t("Mailadresse", "Mail address")}</span><input type="email" bind:value={way.mail} data-first /></label>
      <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={way.phone} /></label>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </form>
    {#snippet foot()}<button class="b p l" form="contact" disabled={doing.now}>{t("Speichern", "Save")}</button><button class="b q l" onclick={() => (what = undefined)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{:else if what && a}
  <Sheet title={what === "off" ? t(`Termin mit ${first(a.name)} absagen`, `Call off the date with ${first(a.name)}`) : what === "no" ? t(`${first(a.name)} absagen`, `Turn ${first(a.name)} down`) : what === "offer" ? t(`${first(a.name)} die Stelle anbieten`, `Offer ${first(a.name)} the job`) : t(`An ${first(a.name)}`, `To ${first(a.name)}`)} onclose={() => (what = undefined)}>
    <div class="stack">
      {#if set && what !== "mail"}<p class="says">{t(`Der Termin, ${moment(set.at!, set.zone)}, fällt damit aus.${send ? ` ${first(a.name)} erfährt es in dieser Mail, und der Kalender räumt sich auf.` : ""}`, `The date, ${moment(set.at!, set.zone)}, is off with this.${send ? ` ${first(a.name)} hears it in this mail, and the calendar clears itself.` : ""}`)}</p>{/if}
      {#if send}
        <label class="field"><span>{t("Betreff", "Subject")}</span><input bind:value={subject} /></label>
        <label class="field"><span>{t("Mail", "Mail")}</span><textarea class="long" bind:value={words}></textarea></label>
      {/if}
      {#if what !== "mail" && a.mail}<label class="check"><input type="checkbox" bind:checked={send} /><span>{t("Diese Mail schicken", "Send this mail")}</span></label>{/if}
      {#if what === "no"}<label class="field"><span>{t("Grund, nur für euch: sachlich und auf die Stelle bezogen", "Reason, for you only: factual and about the job")}</span><input bind:value={why} /></label>{/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#snippet foot()}<button class="b p l" disabled={doing.now} onclick={finish}>{send ? t("Senden", "Send") : t("Eintragen", "Enter it")}</button><button class="b q l" onclick={() => (what = undefined)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .first {
    margin-bottom: 14px;
  }
  .way a {
    display: inline-block;
    padding: 4px 0;
  }
  .tall {
    height: 520px;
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
  /* On a phone the menu starts at the page's edge, or it would run out of it. */
  @media (max-width: 35em) {
    .me .acts {
      position: relative;
    }
    .me .acts > :global(.m) {
      position: static;
    }
    .me .acts :global([role="menu"]) {
      right: auto;
      left: 0;
    }
  }
  .letter,
  .pre {
    white-space: pre-line;
    line-height: 1.65;
    overflow-wrap: anywhere;
  }
  .gap {
    margin-top: 16px;
  }
  .letter {
    max-width: 68ch;
    font-size: 0.9375rem;
  }
  mark {
    padding: 1px 0;
    background: linear-gradient(transparent 62%, color-mix(in oklch, var(--g1) 45%, transparent) 62%);
    color: inherit;
    transition: background var(--d2) var(--ease);
  }
  mark.lit {
    background: color-mix(in oklch, var(--g1) 45%, transparent);
    border-radius: 4px;
  }
  .needs {
    display: grid;
    gap: 6px;
    margin: 0 -12px 14px;
  }
  .needs button,
  .ask {
    display: grid;
    gap: 3px;
    width: 100%;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    text-align: left;
  }
  .needs button:hover {
    background: var(--tint-ink);
  }
  .needs b {
    font-weight: 500;
  }
  .needs span {
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .ask {
    box-shadow: inset 0 0 0 1px var(--field);
  }
  .small + .acts {
    margin-top: 14px;
  }
  .note {
    display: flex;
    gap: 8px;
    margin: 16px 0 10px;
  }
  .note .b {
    height: 40px;
  }
  .said {
    display: grid;
    gap: 16px;
  }
  .said li {
    display: flex;
    gap: 12px;
  }
  .said :global(svg) {
    margin-top: 5px;
    color: var(--mute);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .long {
    min-height: 220px !important;
  }
</style>
