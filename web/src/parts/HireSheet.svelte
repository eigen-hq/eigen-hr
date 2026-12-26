<script lang="ts">
  // Someone new: name, first day, hours and pay. The rest follows from the
  // company's rules, and the steps until the first day plan themselves. A lead
  // fills in the same, and it waits for the yes of who looks after people.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first, go, here, t, talk, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Applicant, type Mate, type TermsLook } from "../api.ts";
  import { add, contracts, iso, week, weekLetters } from "../words.ts";
  import { cents, decimal } from "./number.ts";
  let { whom, applicant, title: role = "", team: of = "", lead: by = "", wish = false, people, more = 0, said = "", onnext, onclose }: { /** Has an account but no file yet. */ whom?: Mate; applicant?: Applicant; title?: string; team?: string; lead?: string; /** A lead asks for them: who looks after people says yes. */ wish?: boolean; people: Mate[]; /** How many come after this one, when it goes one after the other. */ more?: number; /** What happened with the one before. */ said?: string; onnext?: (id: string, said: string) => void; onclose: () => void } = $props();
  /** Said instead of filled in, where there is somebody to say it to. */
  const quick = $derived(!applicant && !!here.me?.model);
  const rules = data(() => api.getRules({}), ["settings"]);
  const next = new Date(new Date().getFullYear(), new Date().getMonth() + 1, 1);
  // svelte-ignore state_referenced_locally
  let name = $state(whom?.name ?? applicant?.name ?? ""), start = $state(whom ? "" : iso(next)), title = $state(whom?.title || role), team = $state(whom?.team || of), lead = $state(whom?.lead || by), kind = $state("open"), until = $state(""), hours = $state(""), days = $state([1, 2, 3, 4, 5]), pay = $state(""), per = $state("month"), leave = $state(""), mail = $state(applicant?.mail ?? ""), left = $state(""), why = $state(""), street = $state(""), town = $state(""), born = $state("");
  /** They were here before this year began, so some of the leave may be gone. */
  const before = $derived(!wish && !!start && start < iso(new Date()));
  const teams = $derived([...new Set(people.map((p) => p.team).filter(Boolean))]);
  const terms = $derived.by(() => {
    const w = Number(hours.replace(",", ".")) || (rules.value?.settings.weekly ?? 2400) / 60, each = Math.round((w * 60) / days.length);
    return { kind, until: kind === "open" ? undefined : until || undefined, week: [0, 1, 2, 3, 4, 5, 6].map((d) => (days.includes(d) ? each : 0)), pay: cents(pay), payPer: per, leave: Number(leave.replace(",", ".")) || undefined };
  });
  /** What to look out for, while one still types: they work here already, nobody works on the first day. */
  let seen = $state.raw<TermsLook>(), n = 0;
  $effect(() => {
    const q = { ...terms, name: name.trim() || undefined, since: start }, mine = ++n;
    if (whom || wish || !start || !days.length || (kind === "fixed" && !until)) return void (seen = undefined);
    const wait = setTimeout(() => api.lookAtTerms(q).then((v) => mine === n && (seen = v), () => mine === n && (seen = undefined)), 250);
    return () => clearTimeout(wait);
  });
  const doing = new Doing();
  /** What there is to know about the wish, once it is on its way. */
  let sent = $state("");
  const ask = () =>
    doing.do(async () => {
      const { leave: _, ...own } = terms;
      sent = (await api.askToHire({ ...own, name: name.trim(), start, title: title.trim() || undefined, team: team.trim() || undefined, ownMail: mail.trim() || undefined, why: why.trim() || undefined })).says;
    }, true);
  const save = () =>
    doing.do(async () => {
      const who = whom; // by the time it is saved the next one may stand here
      const body = { ...terms, name: name.trim(), start, title: title.trim(), team: team.trim(), lead, ownMail: mail.trim() || undefined, street: street.trim() || undefined, town: town.trim() || undefined, born: born || undefined };
      const f = who ? await api.hirePerson({ ...body, person: who.id, left: before ? decimal(left) : undefined }) : applicant ? await api.hireApplicant({ ...body, id: applicant.id }) : await api.hirePerson({ ...body, left: before ? decimal(left) : undefined });
      if (onnext) return onnext(f.person.id, t(`Die Akte von ${first(f.person.name)} steht.`, `${first(f.person.name)}'s file is set.`));
      // Who hires needs a contract next. Where all is said it is written, and only wants a look.
      if (!who && f.stage === "coming" && terms.pay) {
        const c = await api.draftContract({ person: f.person.id });
        if (!c.lacks.length) {
          tell(t(`${first(f.person.name)} ist dabei. Den Vertrag habe ich geschrieben, schau ihn dir an.`, `${first(f.person.name)} is in. I wrote the contract, have a look.`));
          onclose();
          return void go("/papers/" + c.id);
        }
      }
      tell(who ? t(`Die Akte von ${first(f.person.name)} steht.`, `${first(f.person.name)}'s file is set.`) : t(`${first(f.person.name)} ist dabei. Was bis zum ersten Tag zu tun ist, steht in der Akte.`, `${first(f.person.name)} is in. What to do until the first day stands in the file.`), { undo: true });
      onclose();
      void go("/people/" + f.person.id);
    }, true);
  /** The IT's account, the tax adviser's: nobody asks about it again. */
  const aside = () =>
    doing.do(async () => {
      const who = whom!, words = t(`${who.name} arbeitet nicht hier. Ich frage nicht mehr danach.`, `${who.name} does not work here. I will not ask again.`);
      await api.keepAside({ person: who.id, aside: true });
      if (onnext) return onnext(who.id, words);
      tell(words, { undo: true });
      onclose();
    });
  // One sentence is all it takes: it goes straight to the assistant, which
  // enters what is said and lays the contract there.
  let line = $state("");
  const say = () => {
    const words = line.trim();
    if (!words) return;
    onclose();
    void talk.say(whom ? words : wish ? t(`Ich möchte jemanden im Team haben: ${words}`, `I want someone in the team: ${words}`) : t(`Stell ein: ${words}`, `Hire: ${words}`), whom ? { ref: `person/${whom.id}` } : {});
  };
  const like = $derived(whom ? t(`${first(whom.name)} arbeitet seit März 2022 hier, 40 Stunden, 3.100 Euro im Monat`, `${first(whom.name)} has worked here since March 2022, 40 hours, 3,100 euros a month`) : t("Nina Roth fängt am 1. Februar als Bürokauffrau an, 30 Stunden an fünf Tagen, 2.600 Euro im Monat …", "Nina Roth starts on 1 February as an office clerk, 30 hours on five days, 2,600 euros a month …"));
</script>

<Sheet title={whom ? t(`Seit wann ist ${first(whom.name)} dabei?`, `Since when is ${first(whom.name)} here?`) : applicant ? t(`${first(applicant.name)} einstellen`, `Hire ${first(applicant.name)}`) : wish ? t("Wen möchtest du im Team haben?", "Who do you want in the team?") : t("Wer fängt an?", "Who is starting?")} {onclose}>
  {#if sent}<p class="says sent" role="status">{sent}</p>{:else}
  <form class="stack" id="hire" onsubmit={(e) => (e.preventDefault(), wish ? ask() : save())}>
    {#if wish}<p class="t2">{t("Du füllst aus, was du weißt. Das Personal sagt Ja, und du bekommst eine Mail.", "You fill in what you know. HR says yes, and you get a mail.")}</p>{/if}
    {#if more > 0 || said}<p class="t2" role="status">{said} {more < 1 ? "" : more === 1 ? t("Danach kommt noch eine Person.", "One more person comes after this.") : t(`Danach kommen noch ${more}.`, `${more} more come after this.`)}</p>{/if}
    {#if quick}
      <div class="say">
        <label class="field"><span>{t("Sag es in einem Satz, den Rest mache ich", "Say it in one sentence, I do the rest")}</span><textarea rows="3" bind:value={line} placeholder={like} data-first onkeydown={(e) => e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.preventDefault(), say())}></textarea></label>
        <button type="button" class="b" class:p={!!line.trim()} disabled={!line.trim()} onclick={say}><Icon name="ai" size={14} />{t("Los", "Go")}</button>
      </div>
      <p class="or"><span>{t("oder selbst ausfüllen", "or fill it in yourself")}</span></p>
    {/if}
    {#if !whom}<label class="field"><span>{t("Name", "Name")}</span><input bind:value={name} required data-first={quick ? undefined : ""} /></label>{/if}
    <div class="pair">
      <label class="field"><span>{t("Erster Tag", "First day")}</span><input type="date" bind:value={start} required min={whom ? undefined : add(iso(new Date()), -365)} /></label>
      <label class="field"><span>{t("Aufgabe", "Job title")}</span><input bind:value={title} /></label>
      <label class="field"><span>{t("Team", "Team")}</span><input bind:value={team} list="teams" /></label>
      {#if !wish}<label class="field"><span>{t("Leitung", "Lead")}</span><select bind:value={lead}><option value="">{t("Niemand", "Nobody")}</option>{#each people as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>{/if}
      <label class="field"><span>{t("Vertrag", "Contract")}</span><select bind:value={kind}>{#each Object.entries(contracts) as [k, w] (k)}<option value={k}>{t(w.de, w.en)}</option>{/each}</select></label>
      {#if kind !== "open"}<label class="field"><span>{t("Endet am", "Ends on")}</span><input type="date" bind:value={until} min={start} required={kind === "fixed"} /></label>{/if}
    </div>
    <datalist id="teams">{#each teams as x (x)}<option value={x}></option>{/each}</datalist>
    <div class="field"><span>{t("Arbeitstage", "Working days")}</span>
      <div class="days">{#each week as d, i (d)}<button type="button" class="d" aria-pressed={days.includes(d)} onclick={() => (days = days.includes(d) ? days.filter((x) => x !== d) : [...days, d])}>{weekLetters[i]}</button>{/each}</div>
    </div>
    <div class="pair">
      <label class="field"><span>{t("Stunden in der Woche", "Hours a week")}</span><input inputmode="decimal" bind:value={hours} placeholder={String((rules.value?.settings.weekly ?? 2400) / 60)} /></label>
      {#if !wish}<label class="field"><span>{t("Urlaubstage im Jahr", "Days of leave a year")}</span><input inputmode="decimal" bind:value={leave} placeholder={t("wie bei allen", "as for everyone")} /></label>{/if}
      <label class="field"><span>{per === "hour" ? t("Lohn je Stunde", "Pay an hour") : t("Gehalt im Monat", "Pay a month")}</span><input inputmode="decimal" bind:value={pay} placeholder="€" /></label>
      <div class="field"><span>{t("Bezahlt wird", "Paid")}</span><div class="seg" role="radiogroup" aria-label={t("Bezahlt wird", "Paid")}><button type="button" role="radio" aria-checked={per === "month"} onclick={() => (per = "month")}>{t("im Monat", "monthly")}</button><button type="button" role="radio" aria-checked={per === "hour"} onclick={() => (per = "hour")}>{t("je Stunde", "hourly")}</button></div></div>
      {#if before && !applicant}<label class="field"><span>{t("Resturlaub heute, in Tagen", "Leave left today, in days")}</span><input inputmode="decimal" bind:value={left} placeholder={t("falls bekannt", "if you know it")} /></label>{/if}
    </div>
    {#if !whom && !wish}<div class="pair">
      <label class="field"><span>{t("Straße und Hausnummer, für den Vertrag", "Street and number, for the contract")}</span><input bind:value={street} autocomplete="off" /></label>
      <label class="field"><span>{t("Postleitzahl und Ort", "Postcode and town")}</span><input bind:value={town} autocomplete="off" /></label>
      <label class="field"><span>{t("Geburtstag", "Birthday")}</span><input type="date" bind:value={born} max={iso(new Date())} /></label>
    </div>{/if}
    {#if !whom}<label class="field"><span>{t("Private Mailadresse, für alles vor dem ersten Tag", "Private mail address, for everything before the first day")}</span><input type="email" bind:value={mail} /></label>{/if}
    {#if wish}<label class="field"><span>{t("Warum gerade jetzt?", "Why now?")}</span><textarea bind:value={why} rows="2" maxlength="600"></textarea></label>{/if}
    <div aria-live="polite">{#if seen?.says}<p class="says small">{seen.says}</p>{/if}{#each seen?.advice ?? [] as a (a.code)}<p class="says small"><b>{a.title}.</b> {a.why}</p>{/each}</div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>{/if}
  {#snippet foot()}
    {#if sent}<button class="b p l" onclick={onclose}>{t("Gut", "All right")}</button><button class="b q l" onclick={() => (sent = "")}>{t("Noch etwas ändern", "Change something")}</button>{:else}
    <button class="b p l" form="hire" disabled={doing.now || !start || !days.length}>{wish ? t("Um ein Ja bitten", "Ask for a yes") : whom ? t("Eintragen", "Enter it") : t("Einstellen", "Hire")}</button>
    {#if whom?.stage === "new"}<button class="b l" type="button" disabled={doing.now} onclick={aside}>{t("Arbeitet nicht hier", "Does not work here")}</button>{/if}
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}
  {/snippet}
</Sheet>

<style>
  .sent {
    white-space: pre-line;
  }
  .say {
    display: grid;
    justify-items: end;
    gap: 8px;
  }
  .say .field {
    width: 100%;
  }
  .or {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .or::before,
  .or::after {
    content: "";
    flex: 1;
    height: 1px;
    background: var(--field);
  }
  .days {
    display: flex;
    gap: 6px;
  }
  .d {
    flex: 1;
    max-width: 52px;
    height: 36px;
    padding: 0;
    border: 0;
    border-radius: 99px;
    background: var(--field);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .d[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
</style>
