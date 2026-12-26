<script lang="ts">
  // What needs this person, one after the other: the first stands open with
  // its reason and the one step that is best, the others wait as a line. What
  // has time is folded below and says so: whoever is done for today sees it.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { at, call, Doing, first, go, t, talk, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { openAccount, type Handover } from "../account.ts";
  import { api, type Act, type Paper, type Wait } from "../api.ts";
  import { told } from "../back.ts";
  import { iso, longDay, welcome } from "../words.ts";
  import AccountSheet from "./AccountSheet.svelte";
  import Answer from "./Answer.svelte";
  let { waits, quiet = false, again }: { waits: Wait[]; /** Something else on the page is to be decided first. */ quiet?: boolean; again: () => void } = $props();
  const now = $derived(waits.filter((w) => !w.later)), later = $derived(waits.filter((w) => w.later));
  // One that a link from outside names stands open, wherever it is in the list.
  let picked = $state(at.query.get("wait") ?? undefined);
  const open = $derived(waits.some((w) => w.id === picked) ? picked : quiet ? undefined : now[0]?.id);
  const doing = new Doing();
  /** The step that still wants a word or a day from the person. */
  // svelte-ignore state_referenced_locally
  let asks = $state.raw<Act>(), word = $state(""), all = $state(now.findIndex((w) => w.id === picked) > 5), aside = $state(later.some((w) => w.id === picked));
  let given = $state.raw<Handover & { step: string }>();
  const icons: Record<string, IconName> = { leave: "sun", paper: "files", step: "todo", applicants: "user", days: "clock", return: "chat", month: "card", payslip: "card", payslips: "card", confirmation: "files", question: "chat", doctor: "files", term: "calendar", letter: "mail", mail: "mail", reference: "write", setup: "set", family: "home", away: "calendar", wish: "clock", hours: "clock", changed: "write", pin: "key", shift: "user", plan: "calendar", proof: "shield", read: "bk", thing: "key", line: "info", meet: "calendar", course: "bk", talk: "chat" };
  const shown = $derived(all ? now : now.slice(0, 6));

  const did: Record<string, (out: any, of: Record<string, unknown>) => string> = {
    decideLeave: () => t("Gesagt. Die Antwort ist unterwegs.", "Said. The answer is on its way."),
    confirmDays: () => t("Danke, die Tage zählen.", "Thank you, the days count."),
    raiseToMinimumWage: (out) => out.people.map((x: { says: string }) => x.says).join(" "),
    setTerms: () => t("Eingetragen. Das ist der Entwurf dazu.", "Entered. This is the draft for it."),
    answerClosing: () => t("Danke, dann ist alles klar.", "Thank you, then all is settled."),
    askForCover: () => t("Gefragt. Sobald jemand zusagt, steht es im Plan.", "Asked. As soon as somebody says yes, the plan has it."),
    publishPlan: () => t("Ist unterwegs. Jeder hört, was für ihn neu ist.", "On its way. Everyone hears what is new for them."),
    takeShift: () => t("Danke! Wer es wissen muss, erfährt es von mir.", "Thank you! I tell everyone who has to know."),
    passShift: () => t("Alles klar, danke für die Antwort.", "All right, thank you for answering."),
    keepStandIn: (out) => out.says,
    tickStep: (out) => (out.plan === "reference" ? t("Danke. Es steht im Entwurf.", "Thank you. It stands in the draft.") : t("Abgehakt.", "Ticked off.")),
    saySick: (_, of) => (of.person ? t("Eingetragen. Die Schichten bis dahin sind frei.", "Entered. The shifts until then are open.") : t("Eingetragen. Gute Besserung.", "Entered. Get well soon.")),
    recovered: welcome,
    tellPayroll: () => t("Die Mail ans Lohnbüro ist unterwegs.", "The mail to the payroll office is on its way."),
    sendPaper: () => t("Ist noch einmal unterwegs.", "On its way once more."),
    sendMailAgain: () => t("Ist noch einmal unterwegs.", "On its way once more."),
    dropMail: () => t("Gut, die Mail ist weg.", "All right, the mail is gone."),
    tellChild: () => t("Gesagt.", "Said."),
    tellPayrollOfChild: () => t("Die Mail ans Lohnbüro ist unterwegs.", "The mail to the payroll office is on its way."),
    decideWish: () => t("Gesagt. Die Antwort ist unterwegs.", "Said. The answer is on its way."),
    askLeave: () => t("Steht. Das Zeitkonto geht damit von selbst herunter.", "Settled. The time account goes down with it by itself."),
    keepExtra: () => t("Geht mit dem Lohn raus und ist vom Konto weg.", "Goes out with the pay and is off the account."),
    tellDay: () => t("Danke, der Tag zählt.", "Thank you, the day counts."),
    agreeDays: () => t("Gut, es bleibt so.", "Good, it stays like that."),
    cancelAbsence: () => t("Gut, das ist zurückgegeben.", "Good, that is given back."),
    putOff: (_, of) => /^(worked|back)-/.test(String(of.wait)) ? t("Gut, dabei bleibt es.", "Good, it stays that way.") : t("Ich frage in vier Wochen wieder.", "I ask again in four weeks."),
    handOutPayslips: () => t("Verteilt. Jeder findet die eigene in der eigenen Akte.", "Handed out. Everyone finds their own in their own file."),
    askPayrollOffice: () => t("Die Frage ist unterwegs.", "The question is on its way."),
    handOutConfirmation: () => t("Bestätigt und ausgehändigt.", "Confirmed and handed out."),
    remindInterview: () => t("Die Erinnerung ist unterwegs.", "The reminder is on its way."),
    moveApplicant: () => t("Abgeschlossen. Was gespeichert ist, löscht sich nach der Frist von selbst.", "Closed. What is stored deletes itself once the time is up."),
    readAnswer: () => t("Gern.", "You are welcome."),
    remindAbout: (out) => (out.people.length ? t(`Erinnert: ${out.people.map(first).join(", ")}.`, `Reminded: ${out.people.map(first).join(", ")}.`) : t("Heute ging schon eine Mail raus. Oder sie sind gerade nicht da.", "A mail went out today already. Or they are away right now.")),
    answerBriefing: () => t("Gut. Jetzt fehlt nur noch die Bestätigung.", "Good. Now only the yes is missing."),
    confirmThings: () => t("Danke.", "Thank you."),
    handOutThings: () => t("Eingetragen. Es wird mit einem Klick bestätigt.", "Entered. It is confirmed with one press."),
    takeThingsBack: () => t("Eingetragen, alles ist zurück.", "Entered, everything is back."),
    linkAccident: () => t("Danke, dann weiß ich Bescheid.", "Thank you, then I know."),
    accidentReported: () => t("Gut, dann ist das erledigt.", "Good, then that is done."),
    learnFromAccident: () => t("Danke. Das ist damit erledigt.", "Thank you. That is done with it."),
    proposeOneOnOne: (out) => t(`${first(out.name)} weiß Bescheid. Ihr sprecht am ${longDay(out.day)}.`, `${first(out.name)} knows. You talk on ${longDay(out.day)}.`),
    moveOneOnOne: (out) => t(`Ihr sprecht am ${longDay(out.day)}. Die Mail ist unterwegs.`, `You talk on ${longDay(out.day)}. The mail is on its way.`),
    tickAgreement: () => t("Schön, das ist geschafft.", "Good, that is done."),
    closeAccount: () => t("Das Konto schließt am letzten Tag von selbst.", "The account closes by itself on the last day."),
  };
  /** What the log does not take back, with the call that does. */
  const backs: Record<string, (out: any) => Promise<unknown>> = {
    askLeave: (a) => api.cancelAbsence({ id: a.id }),
    openJob: (j) => api.closeJob({ id: j.id }),
    proposeOneOnOne: (x) => api.dropOneOnOne({ id: x.id }),
    tickAgreement: (x) => api.tickAgreement({ id: x.id, done: !x.done }),
  };
  async function press(a: Act, w: Wait, value?: string) {
    if (!a.op) return go(a.page ?? "/");
    if (a.op === "openAccount" && w.person)
      return doing.do(async () => {
        const g = await openAccount(w.person!, w.name ?? "");
        if (g) given = { ...g, step: w.id };
        else again();
      }, true);
    if (a.asks && value === undefined) return (asks = a), (word = a.asks === "doctorTo" ? iso(new Date()) : ""), undefined;
    const input = { ...a.in, ...(a.asks && value ? { [a.asks]: value } : {}) };
    await doing.do(async () => {
      const out = await call<Paper>(a.op, input);
      asks = undefined;
      picked = undefined;
      if (/^draft|^offerReturnTalk/.test(a.op)) return go("/papers/" + out.id);
      if (!out) return again(); // it waits on this device for a connection, and that was said
      const says = did[a.op]?.(out, input) ?? t("Erledigt.", "Done."), back = backs[a.op];
      if (back) told(says, () => back(out));
      else tell(says, { undo: true });
      // Other terms need a paper that both agree to.
      if (a.op === "setTerms") void go("/papers/" + (await call<Paper>("draftContract", { person: w.person, kind: "change" })).id);
      again();
    }, true);
  }
  /** A question without who asked it, for a rule everyone reads. */
  const asked = (w: Wait) => (/^[„“]/.test(w.why) ? w.why.slice(1, -1) : w.title.replace(/^.*? (fragt|asks): /, ""));
  /** It is open already: on to what one can do about it. */
  const step = (head: HTMLElement) => head.closest("article")?.querySelector<HTMLElement>(".acts :is(button, a, input)")?.focus();
  const pick = (id: string) => ((picked = id), (asks = undefined), (doing.fault = undefined));
</script>

{#snippet one(w: Wait)}
    {@const on = w.id === open}
    <article class="card" class:need={on}>
      <div class="top">
        <button class="h" aria-expanded={on} onclick={(e) => (on ? step(e.currentTarget) : pick(w.id))}>
          {#if w.name}<Avatar name={w.name} size={on ? 40 : 32} />{:else}<span class="ic" class:on><Icon name={icons[w.kind] ?? "todo"} size={on ? 18 : 15} /></span>{/if}
          <span class="t" class:t-title={on}>{w.title}</span>
          {#if !on && w.later && w.due}<small>{t(`bis ${longDay(w.due)}`, `by ${longDay(w.due)}`)}</small>{/if}
          {#if !on}<Icon name="caret" size={14} />{/if}
        </button>
        {#if on}<button class="b q round" aria-label={t("Dazu etwas fragen", "Ask about this")} title={t("Dazu etwas fragen", "Ask about this")} onclick={() => talk.begin({ ref: w.person ? `person/${w.person}` : w.kind, label: w.title })}><Icon name="ai" size={16} /></button>{/if}
      </div>
      {#if on}
        <p class="says">{w.why}</p>
        {#if doing.fault}<Fault fault={doing.fault} small />{/if}
        {#if asks?.op === "answerQuestion"}
          <Answer {...asks.in as { id: string }} name={w.name ?? ""} words={asked(w)} onclose={() => (asks = undefined)} ondone={again} />
        {:else if asks}
          <form class={asks.op === "tickStep" ? "stack" : "acts"} class:low={asks.asks === "day" || asks.asks === "last"} onsubmit={(e) => (e.preventDefault(), press(asks!, w, word))}>
            {#if asks.asks === "doctorTo"}
              <label class="field"><span>{t("Krankgeschrieben bis", "Signed off until")}</span><input type="date" bind:value={word} required /></label>
            {:else if asks.asks === "last"}
              <label class="field"><span>{t("Letzter kranker Tag", "Last day sick")}</span><input type="date" bind:value={word} min={iso(new Date())} required /></label>
            {:else if asks.asks === "day"}
              <label class="field"><span>{t("Welcher Tag?", "Which day?")}</span><input type="date" bind:value={word} min={iso(new Date())} required /></label>
            {:else if asks.op === "tickStep"}
              <!-- svelte-ignore a11y_autofocus -->
              <label class="field"><span>{t("Deine Worte", "Your words")}</span><textarea class="tall" bind:value={word} autofocus required></textarea></label>
            {:else}
              <!-- svelte-ignore a11y_autofocus -->
              <input class="in" bind:value={word} autofocus placeholder={asks.op === "decideWish" ? t("Der Grund, am besten mit einem Vorschlag", "The reason, best with a suggestion") : asks.op === "learnFromAccident" ? t("Die langen Handschuhe hängen jetzt am Ofen", "The long gloves now hang by the oven") : t("Ein Satz dazu, wenn du magst", "A sentence with it, if you like")} required={["decideWish", "learnFromAccident"].includes(asks.op ?? "")} aria-label={t("Ein Satz dazu", "A sentence with it")} />
            {/if}
            {#snippet acts(a: Act)}
              <button class="b p l" disabled={doing.now}>{a.asks === "day" ? t("Diesen Tag vorschlagen", "Propose this day") : a.label}</button>
              <button type="button" class="b q l" onclick={() => (asks = undefined)}>{t("Zurück", "Back")}</button>
            {/snippet}
            {#if asks.op === "tickStep"}<div class="acts">{@render acts(asks)}</div>{:else}{@render acts(asks)}{/if}
          </form>
        {:else}
          <div class="acts">
            {#if w.do}<button class="b p l" disabled={doing.now} onclick={() => press(w.do!, w)}>{w.do.label}</button>{/if}
            {#each w.other ?? [] as o, i (i)}<button class="b l" disabled={doing.now} onclick={() => press(o, w)}>{o.label}</button>{/each}
            {#if w.page && w.page !== w.do?.page}<a class="b q l" href={w.page}>{t("Mehr dazu", "More about it")}</a>{/if}
          </div>
        {/if}
      {/if}
    </article>
{/snippet}

<div class="w">
  {#each shown as w (w.id)}{@render one(w)}{/each}
  {#if now.length > shown.length}<button class="b" onclick={() => (all = true)}>{t(`${now.length - shown.length} weitere zeigen`, `Show ${now.length - shown.length} more`)}</button>{/if}
  {#if later.length}
    <button class="aside" aria-expanded={aside} onclick={() => (aside = !aside)}><Icon name="clock" size={16} /><span>{t("Das hat Zeit", "This has time")}</span><span class="n">{later.length}</span><Icon name="caret" size={14} /></button>
    {#if aside}{#each later as w (w.id)}{@render one(w)}{/each}{/if}
  {/if}
</div>
{#if given}<AccountSheet a={given} step={given.step} onclose={() => (given = undefined)} ondone={again} />{/if}

<style>
  form.stack .tall {
    min-height: 96px;
  }
  .w {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
    justify-items: stretch;
  }
  .card {
    display: grid;
    gap: 14px;
    padding: 0;
  }
  .card.need {
    padding: var(--s5);
  }
  .top {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }
  .h {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 14px;
    min-width: 0;
    padding: 12px var(--s5);
    border: 0;
    border-radius: inherit;
    background: none;
    text-align: left;
    font-weight: 500;
  }
  .need .h {
    padding: 0;
    cursor: default;
  }
  .says {
    white-space: pre-line;
  }
  .t {
    flex: 1;
    min-width: 0;
    text-wrap: balance;
  }
  .h > :global(svg:last-child) {
    color: var(--mute);
    rotate: -90deg;
  }
  .ic {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--field);
  }
  .ic.on {
    width: 40px;
    height: 40px;
  }
  .low {
    align-items: flex-end;
  }
  form .in {
    flex: 1 1 15rem;
  }
  .w > .b {
    justify-self: start;
  }
  .h small {
    flex: none;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  /* No card: nothing here wants to be done. */
  .aside {
    display: flex;
    align-items: center;
    gap: 10px;
    justify-self: start;
    min-height: var(--h-l);
    padding: 0 var(--s4);
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--t2);
    font-weight: 500;
  }
  .aside:hover {
    background: var(--field);
  }
  .aside > :global(svg:last-child) {
    transition: rotate var(--d1) var(--ease);
  }
  .aside[aria-expanded="true"] > :global(svg:last-child) {
    rotate: 180deg;
  }
  .n {
    font-variant-numeric: tabular-nums;
    color: var(--mute);
  }
  @media (max-width: 45em) {
    .card.need {
      padding: var(--s4);
    }
    .h {
      padding: 12px var(--s4);
    }
  }
</style>
