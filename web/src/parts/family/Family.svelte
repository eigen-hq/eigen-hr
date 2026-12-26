<script lang="ts" module>
  export type Sheets = "pick" | "child" | "born" | "lost" | "parental" | "hours" | "care" | "sick" | "back";
</script>

<script lang="ts">
  // What is big and rare in a life: a child, time with it, someone who needs
  // care, other hours. Shows only what is there; the way in is one button.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { data, day, Doing, first, go, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Family, type Step } from "../../api.ts";
  import { between, iso, longDay } from "../../words.ts";
  import SickSheet from "../SickSheet.svelte";
  import BornSheet from "./BornSheet.svelte";
  import CareSheet from "./CareSheet.svelte";
  import ChildSheet from "./ChildSheet.svelte";
  import HoursSheet from "./HoursSheet.svelte";
  import LossSheet from "./LossSheet.svelte";
  import ParentalSheet from "./ParentalSheet.svelte";
  import Road from "./Road.svelte";
  let { person, name = "", may = true, plan = [], open = $bindable(), ondone }: { person?: string; /** Empty: one's own. */ name?: string; /** Themself, or who looks after people. */ may?: boolean; plan?: Step[]; open?: Sheets; ondone?: () => void } = $props();
  const today = iso(new Date());
  const family = data(() => api.getFamily({ person }), ["children", "wishes", "absences", "terms", "people"]);
  const f = $derived<Family | undefined>(family.value), c = $derived(f?.child), who = $derived(first(name));
  const doing = new Doing();
  const done = () => (family.again(), ondone?.());
  const close = () => (open = undefined);
  const birth = $derived(c?.born || c?.due || "");
  const days = $derived(birth ? between(today, birth) : 0), weeks = $derived(Math.floor(days / 7));
  const later = $derived((f?.parental ?? []).filter((s) => s.to >= today));
  // Once everyone is back at work and nothing is planned, the card goes.
  const shows = $derived(!!f && ((!!c && (!c.born || (c.rests?.to ?? "") >= today || between(c.born, today) < 120)) || later.length > 0));
  const fresh = $derived(!!c && !c.born && c.told.slice(0, 10) >= today);
  const near = $derived(!!c && !c.born && days <= 21);
  const its = $derived(name ? t("das Kind", "the child") : t("dein Kind", "your child"));
  const title = $derived.by(() => {
    if (c && !c.born) {
      const left = days < 0 ? t("Jeden Tag kann es so weit sein.", "It can be any day now.") : weeks > 1 ? t(`In ${weeks} Wochen ist ${its} da.`, `In ${weeks} weeks ${its} is here.`) : weeks === 1 ? t(`In einer Woche ist ${its} da.`, `In a week ${its} is here.`) : t(`In ein paar Tagen ist ${its} da.`, `In a few days ${its} is here.`);
      return fresh && !name ? t("Herzlichen Glückwunsch.", "Congratulations.") : left;
    }
    if (c?.born && between(c.born, today) < 28) return name ? t("Das Kind ist da.", "The child is here.") : t("Herzlich willkommen, kleiner Mensch.", "Welcome, little one.");
    if (later[0] && later[0].from > today) return t(`Elternzeit ab dem ${longDay(later[0].from)}.`, `Parental leave from ${longDay(later[0].from)}.`);
    return f?.back ? (name ? t(`Wieder da am ${longDay(f.back)}.`, `Back on ${longDay(f.back)}.`) : t(`Am ${longDay(f.back)} sehen wir uns wieder.`, `We see you again on ${longDay(f.back)}.`)) : t("Zeit zu Hause.", "Time at home.");
  });
  const says = $derived.by(() => {
    if (!c) return "";
    const at = c.rests && longDay(c.rests.from), to = c.rests && longDay(c.rests.to);
    if (c.role === "mother") {
      if (c.born) return later.length ? t(`Der Mutterschutz geht bis zum ${to}, danach kommt die Elternzeit.`, `The protection goes until ${to}, then parental leave follows.`) : name ? t(`Der Mutterschutz geht bis zum ${to}.`, `The protection goes until ${to}.`) : t(`Bis zum ${to} bist du im Mutterschutz. Was danach kommt, entscheidest du.`, `You are protected until ${to}. What comes after is yours to decide.`);
      if (c.rests!.from <= today) return name ? t(`${who} ist im Mutterschutz, bis voraussichtlich ${to}.`, `${who} is protected and at home, probably until ${to}.`) : t("Du bist zu Hause, mit vollem Gehalt. Ruh dich aus, hier läuft alles.", "You are at home, with full pay. Rest, everything runs here.");
      return name ? t(`Ab dem ${at} ist ${who} zu Hause. Bis dahin höchstens achteinhalb Stunden am Tag, nicht vor 6 und nicht nach 20 Uhr, nichts Schweres.`, `${who} is at home from ${at} on. Until then eight and a half hours a day at most, not before 6 and not after 20:00, nothing heavy.`)
        : t(`Ab dem ${at} bist du zu Hause, mit vollem Gehalt. Bis dahin arbeitest du nicht vor 6 und nicht nach 20 Uhr und hebst nichts Schweres. Zur Vorsorge gehst du einfach, die Zeit ist bezahlt.`, `From ${at} on you are at home, with full pay. Until then you do not work before 6 or after 20:00 and lift nothing heavy. For check-ups you just go, the time is paid.`);
    }
    if (c.born) return later.length ? "" : name ? "" : t("Bis zum dritten Geburtstag kannst du Elternzeit nehmen, auch in Abschnitten.", "Until the third birthday you can take parental leave, in parts too.");
    if (later.length) return t(`Die Elternzeit beginnt ${later[0]!.from === c.due ? "mit der Geburt" : `am ${longDay(later[0]!.from)}`}. Kommt das Kind früher oder später, rückt alles mit.`, `Parental leave begins ${later[0]!.from === c.due ? "with the birth" : `on ${longDay(later[0]!.from)}`}. If the child comes sooner or later, everything moves along.`);
    if (name || c.parentalBy! < today) return "";
    const from = c.parentalBest!.from;
    return from > today ? t(`Möchtest du von Anfang an Elternzeit, melde sie zwischen dem ${longDay(from)} und dem ${longDay(c.parentalBy!)} an. Früher schützt sie dich noch nicht vor einer Kündigung. Ich erinnere dich.`, `If you want parental leave from the start, ask for it between ${longDay(from)} and ${longDay(c.parentalBy!)}. Sooner, it does not protect you from a notice yet. I remind you.`)
      : t(`Möchtest du von Anfang an Elternzeit, sag es bis zum ${longDay(c.parentalBy!)}. Ablehnen kann sie niemand.`, `If you want parental leave from the start, say so by ${longDay(c.parentalBy!)}. Nobody can refuse it.`);
  });
  const marks = $derived(
    ([
      [c?.rests && !c.born ? t("Zu Hause ab", "At home from") : "", c?.rests?.from],
      [c ? (c.born ? t("Geboren", "Born") : t("Das Kind kommt um den", "The child comes around")) : "", birth],
      [c?.rests && (c.born || c.rests.from <= today || !later.length) ? t("Mutterschutz bis", "Protected until") : "", c?.rests?.to],
      [later.length ? t("Elternzeit bis", "Parental leave until") : "", later.findLast((s) => !f?.back || s.to < f.back)?.to],
      [f?.back ? t("Wieder da", "Back") : "", f?.back],
      [f?.back ? t("Wieder zu Hause ab", "At home again from") : "", later.find((s) => s.from > f!.back!)?.from],
    ] as [string, string | undefined][]).filter(([l, d]) => l && d) as [string, string][],
  );
  const wishes = $derived((f?.wishes ?? []).filter((w) => w.state === "asked" || (w.decided && between(w.decided.slice(0, 10), today) < 45)).slice(0, 3));
  const paper = $derived(plan.filter((s) => s.plan === "family" && s.who !== "person" && ["authority", "place", "payroll", "born", "cover", "return", "first"].includes(s.key ?? "")));
  // What is up can be done right here, as on the start page.
  const [see, send, tick] = [t("Brief ansehen", "See the letter"), t("Dem Lohnbüro schicken", "Send to the payroll office"), t("Erledigt", "Done")];
  const does = (s: Step) => (s.key === "authority" || s.key === "place" ? see : s.key === "payroll" || s.key === "born" ? send : tick);
  const step = (s: Step) =>
    doing.do(async () => {
      if (does(s) === see) return go("/papers/" + (await api.draftFamilyLetter({ person: s.person, which: s.key === "place" ? "talk" : "authority" })).id);
      if (does(s) === send) await api.tellPayrollOfChild({ person: s.person }), tell(t("Die Mail ans Lohnbüro ist unterwegs.", "The mail to the payroll office is on its way."));
      else await api.tickStep({ id: s.id }), tell(t("Abgehakt.", "Ticked off."), { undo: true });
      done();
    });
  const choices = $derived([
    ...(c && !c.born ? [] : [["child", "spark", name ? t("Bekommt ein Kind", "Is having a child") : t("Ich bekomme ein Kind", "I am having a child"), name ? t("Schutz, Fristen und Briefe rechne ich aus", "I work out protection, dates and letters") : t("Auch als Vater. Es bleibt unter uns, bis du es erzählst", "As a father too. It stays between us until you tell")]]),
    ["sick", "home", name ? t("Das Kind ist krank", "The child is sick") : t("Mein Kind ist krank", "My child is sick"), t("Zu Hause bleiben, ab sofort", "Stay at home, right now")],
    ["care", "phone", name ? t("Ein Angehöriger braucht Pflege", "A relative needs care") : t("Jemand braucht mich", "Someone needs me"), t("Zehn Tage sofort, länger mit etwas Vorlauf", "Ten days at once, longer with a word ahead")],
    ["parental", "sun", t("Elternzeit", "Parental leave"), t("Ein Recht, auch für größere Kinder", "A right, for older children too")],
    ["hours", "clock", t("Andere Stunden", "Other hours"), t("Weniger, mehr oder an anderen Tagen", "Fewer, more or on other days")],
  ] as [Sheets, IconName, string, string][]);
  const tellLead = () => doing.do(async () => (await api.tellChild({ person, leadKnows: true }), tell(t(`${f!.lead} weiß es jetzt.`, `${f!.lead} knows now.`), { undo: true }), done()));
  const back = (id: string) => doing.do(async () => (await api.takeWishBack({ id }), tell(t("Zurückgenommen.", "Taken back."), { undo: true }), done()));
  let day1 = $state("");
  const move = () => doing.do(async () => {
    const w = await api.moveReturn({ person, back: day1 });
    tell(t(`Gefragt. Eine Antwort kommt bis zum ${longDay(w.answerBy)}.`, `Asked. An answer comes by ${longDay(w.answerBy)}.`), { undo: true });
    done();
    close();
  }, true);
</script>

{#if shows && f}
  <section class="card fam">
    <div class="txt">
      <h2 class="t-num">{title}</h2>
      {#if says}<p class="says">{fresh && !name && weeks > 1 ? t(`In ${weeks} Wochen ist dein Kind da. `, `In ${weeks} weeks your child is here. `) : ""}{says}</p>{/if}
    </div>
    <Road child={c} parental={f.parental} back={f.back} />
    <dl>{#each marks as [l, d] (l)}<div><dt>{l}</dt><dd>{longDay(d)}</dd></div>{/each}</dl>
    {#if paper.length}
      <ul class="pa">{#each paper as s (s.id)}<li class:done={s.done}><Icon name={s.done ? "check" : "clock"} size={14} /><span>{s.title}</span><small>{s.done ? day(s.done) : s.due && s.due > today ? t(`ab ${longDay(s.due)}`, `from ${longDay(s.due)}`) : t("jetzt dran", "up now")}</small>{#if !s.done && !(s.due && s.due > today)}<button class="b" disabled={doing.now} onclick={() => step(s)}>{does(s)}</button>{/if}</li>{/each}</ul>
      {#if doing.fault && !open}<Fault fault={doing.fault} small />{/if}
    {/if}
    {#if c && may && !c.born && f.lead}
      <p class="says small knows"><Icon name="lock" size={14} /><span>{c.leadKnows ? t(`${f.lead} weiß es, sonst nur, wer sich um Personal kümmert.`, `${f.lead} knows, and who looks after people. Nobody else.`) : later.length ? (name ? t(`${f.lead} weiß, dass ${who} in der Zeit nicht da ist, aber nicht, warum.`, `${f.lead} knows that ${who} is away then, but not why.`) : t(`${f.lead} weiß, dass du in der Zeit nicht da bist, aber nicht, warum.`, `${f.lead} knows that you are away then, but not why.`)) : t(`Es weiß nur, wer sich um Personal kümmert. ${f.lead} noch nicht.`, `Only who looks after people knows. ${f.lead} does not yet.`)}</span>{#if !c.leadKnows && !name}<button class="b" disabled={doing.now} onclick={tellLead}>{t(`${f.lead} Bescheid sagen`, `Tell ${f.lead}`)}</button>{/if}</p>
    {/if}
    {#if may}
      <div class="acts">
        {#if near}<button class="b p l" onclick={() => (open = "born")}>{name ? t("Das Kind ist da", "The child is here") : t("Unser Kind ist da", "Our child is here")}</button>{/if}
        {#if !later.length}<button class="b l" class:p={!near && !name} onclick={() => (open = "parental")}>{t("Elternzeit planen", "Plan parental leave")}</button>
        {:else}<button class="b l" onclick={() => ((day1 = f!.back ?? ""), (open = "back"))}>{t("Anders zurückkommen", "Come back on another day")}</button>{/if}
        {#if c && between(birth, today) < 120}<button class="b q l" onclick={() => (open = "child")}>{t("Etwas hat sich geändert", "Something has changed")}</button>{/if}
      </div>
    {/if}
  </section>
{/if}
{#each wishes as w (w.id)}
  <section class="card wish">
    <div>
      <p class="eyebrow">{name ? t(`Wunsch von ${who}`, `A wish of ${who}`) : t("Dein Wunsch", "Your wish")}</p>
      <p class="t-title">{w.says[0]!.toUpperCase() + w.says.slice(1)}</p>
      <p class="says">
        {#if w.state === "asked"}{t(`Eine Antwort kommt bis zum ${longDay(w.answerBy)}.`, `An answer comes by ${longDay(w.answerBy)}.`)}{w.silence ? t(" Kommt keine, gilt es als Ja.", " If none comes, it counts as a yes.") : ""}
        {:else if w.state === "yes"}{t("Zugesagt.", "Agreed.")} {w.answer ?? ""}
        {:else}{t("Das geht leider nicht.", "Sadly this does not work.")} {w.answer ?? ""}{/if}
      </p>
    </div>
    {#if w.state === "asked" && may}<button class="b l" disabled={doing.now} onclick={() => back(w.id)}>{t("Zurückziehen", "Withdraw")}</button>{/if}
  </section>
{/each}

{#if open === "pick"}
  <Sheet title={name ? t(`Was ist bei ${who} los?`, `What is up with ${who}?`) : t("Was ist los?", "What is up?")} onclose={close}>
    <div class="rows pick">{#each choices as [k, icon, l, s] (k)}<button class="row" onclick={() => (open = k)}><Icon name={icon} size={18} /><span class="mid"><b>{l}</b><small>{s}</small></span><Icon name="arrow" size={14} /></button>{/each}</div>
  </Sheet>
{:else if open === "child"}<ChildSheet {person} name={who} child={c && !(c.born && between(c.born, today) > 120) ? c : undefined} lead={f?.lead} open={(x) => (open = x)} onclose={close} ondone={done} />
{:else if open === "born" && c}<BornSheet {person} name={who} child={c} onclose={close} ondone={done} />
{:else if open === "lost"}<LossSheet {person} name={who} mother={c?.role !== "parent"} lead={f?.lead} onclose={close} ondone={done} />
{:else if open === "parental" && f}<ParentalSheet {person} name={who} child={c} had={f.parental} onclose={close} ondone={done} />
{:else if open === "hours"}<HoursSheet {person} name={who} onclose={close} ondone={done} />
{:else if open === "care"}<CareSheet {person} name={who} onclose={close} ondone={done} />
{:else if open === "sick"}<SickSheet {person} {name} child onclose={close} ondone={done} />
{:else if open === "back"}
  <Sheet title={name ? t(`Wann kommt ${who} zurück?`, `When is ${who} back?`) : t("Wann möchtest du wieder da sein?", "When would you like to be back?")} onclose={close}>
    <div class="stack">
      <p class="says">{t("Früher oder später geht beides, wenn die Firma zustimmt. Ich frage und sage dir Bescheid.", "Sooner or later both work if the company agrees. I ask and let you know.")}</p>
      <label class="field"><span>{t("Erster Arbeitstag", "First day of work")}</span><input type="date" bind:value={day1} min={today} data-first /></label>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#snippet foot()}<button class="b p l" disabled={!day1 || day1 === f?.back || doing.now} onclick={move}>{t("Fragen", "Ask")}</button><button class="b q l" onclick={close}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .fam {
    display: grid;
    gap: 20px;
  }
  .txt {
    display: grid;
    gap: 10px;
  }
  .txt .says {
    max-width: 62ch;
  }
  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9.375rem, 1fr));
    gap: 12px 24px;
  }
  dt {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  dd {
    font-weight: 600;
  }
  .knows {
    display: grid;
    grid-template-columns: auto minmax(0, max-content) auto;
    justify-content: start;
    align-items: center;
    gap: 8px 10px;
  }
  @media (max-width: 45em) {
    .knows .b {
      grid-column: 2;
      justify-self: start;
    }
  }
  .pa {
    display: grid;
    gap: 8px;
  }
  .pa li {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .pa li:has(button) {
    flex-wrap: wrap;
  }
  .pa button {
    margin-left: auto;
  }
  .pa .done span {
    color: var(--t2);
  }
  .pa .done :global(svg) {
    color: var(--ok);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  .wish {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 14px 24px;
  }
  .wish > div {
    display: grid;
    flex: 1 1 17.5rem;
    gap: 6px;
  }
  .pick .row {
    min-height: 60px;
  }
  .pick .mid {
    display: grid;
    gap: 2px;
  }
  .pick small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
</style>
