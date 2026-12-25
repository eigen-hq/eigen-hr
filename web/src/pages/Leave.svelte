<script lang="ts">
  // My time off: the year as days, what is left, and what is coming.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, Doing, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Absence, type FreeDay } from "../api.ts";
  import BackSheet, { ahead } from "../parts/BackSheet.svelte";
  import Beads from "../parts/Beads.svelte";
  import Calendar from "../parts/Calendar.svelte";
  import CourseSheet from "../parts/CourseSheet.svelte";
  import Family, { type Sheets } from "../parts/family/Family.svelte";
  import LeaveSheet from "../parts/LeaveSheet.svelte";
  import SevereSheet from "../parts/SevereSheet.svelte";
  import SickSheet from "../parts/SickSheet.svelte";
  import StandIn from "../parts/StandIn.svelte";
  import Year from "../parts/Year.svelte";
  import { days, howLong, iso, longDay, off, span } from "../words.ts";
  let { me }: { me: Me } = $props();
  const current = new Date().getFullYear();
  const year = $derived(Number(at.query.get("year")) || current);
  const leave = data(() => api.getLeave({ year }), ["absences", "terms", "people", "settings"]);
  const file = data(() => api.getPerson({}), ["absences", "people"]);
  const free = data(() => api.listAway({ from: `${year}-01-01`, to: `${year}-12-31` }), ["freedays"]);
  const y = $derived(leave.value);
  const today = iso(new Date());
  const all = $derived(file.value?.absences ?? []);
  // A no stays in sight, with its reason, until the person has asked for something else.
  const open = (a: Absence) => a.state === "no" && a.first > today && !all.some((b) => b.asked > a.decided!);
  const next = $derived(all.filter((a) => ((a.state === "yes" || a.state === "asked") && (a.last || today) >= today) || open(a)).sort((a, b) => a.first.localeCompare(b.first)));
  let whole = $state(false);
  const past = $derived(all.filter((a) => !next.includes(a) && a.state !== "gone" && a.first.slice(0, 4) === String(year)));
  let sheet = $state<"leave" | "sick" | "severe">(), back = $state.raw<{ a: Absence; holidays: FreeDay[] }>(), from = $state(""), to = $state("");
  // A reminder leads right to the sheet it is about.
  const plan = at.query.get("plan");
  let big = $state<Sheets | undefined>(plan === "parental" || plan === "hours" ? plan : undefined);
  const again = () => (leave.again(), file.again());
  const rested = () => doing.do(async () => (await api.childLost({ works: true }), again()));
  const doing = new Doing();
  let paper = $state(at.query.get("course") ?? "");
  const lacking = $derived(all.find((a) => a.id === paper && a.state === "asked"));
  const by = (a: Absence) => (!a.course?.answerBy ? "" : a.course.silence ? t(`Kommt bis zum ${longDay(a.course.answerBy)} nichts, gilt es als Ja.`, `If nothing comes by ${longDay(a.course.answerBy)}, it counts as a yes.`) : t(`Die Antwort ist bis zum ${longDay(a.course.answerBy)} fällig.`, `The answer is due by ${longDay(a.course.answerBy)}.`));
  const drop = (id: string) => doing.do(async () => (await api.cancelAbsence({ id }), tell(t("Zurückgenommen. Die Tage sind wieder frei.", "Taken back. The days are free again."), { undo: true }), file.again(), leave.again()));
  // Of several days they choose which; the holidays in between are none of them.
  const giveBack = (a: Absence) =>
    a.state === "yes" && a.days > 1 ? doing.do(async () => void (back = { a, holidays: (await api.listAway({ from: a.first, to: a.last! })).holidays ?? [] })) : drop(a.id);
  const over = (a: Absence) => !!a.last && a.first < today && !ahead(a, free.value?.holidays ?? []).length;
  const answer = (id: string, yes: boolean) => doing.do(async () => (await api.answerClosing({ id, yes }), tell(yes ? t("Danke, so machen wir es.", "Thank you, that is how we do it.") : t("Gut, dann wird die Zeit bezahlt.", "Fine, then the time is paid."), { undo: true }), file.again()));
  const left = $derived(y ? Math.max(0, y.left - y.asked) : 0);
</script>

<div class="page">
  <header class="head headrow">
    <div>
      <p class="eyebrow">{t(`Dein Urlaub ${year}`, `Your leave in ${year}`)}</p>
      <h1 class="headline">{!y ? " " : !y.days ? t("Hier steht bald dein Urlaub.", "Your leave will stand here soon.") : y.unsure ? t(`Höchstens noch ${days(left)}.`, `At most ${days(left)} left.`) : left ? t(`Noch ${days(left)} frei.`, `${days(left)} still free.`) : t("Alles verplant.", "All planned.")}</h1>
      {#if y && !y.days}<p class="lead">{t("Sobald dein erster Tag und deine Stunden eingetragen sind, rechne ich ihn aus.", "I work it out as soon as your first day and hours are entered.")}</p>
      {:else if y?.unsure}<p class="lead">{t("Was du vor dieser App schon genommen hast, fehlt noch. Fragen kannst du trotzdem, dann entscheidet ein Mensch.", "What you took before this app is still missing. You can ask all the same, a person then decides.")}</p>
      {:else if y?.lapses && y.going}<p class="lead">{t(`${days(y.going)} von früher ${y.going === 1 ? "verfällt" : "verfallen"} am ${longDay(y.lapses)}. ${y.going === 1 ? "Nimm den" : "Nimm die"} zuerst.`, `${days(y.going)} from before ${y.going === 1 ? "lapses" : "lapse"} on ${longDay(y.lapses)}. Take ${y.going === 1 ? "it" : "those"} first.`)}</p>
      {:else if y && left > 0 && year === current && new Date().getMonth() >= 9}<p class="lead">{t("Was am Jahresende übrig ist, kommt mit ins nächste Jahr, wenn es nicht verfällt. Ich sage dir rechtzeitig Bescheid.", "What is left at the end of the year moves into the next one unless it lapses. I will tell you in time.")}</p>{/if}
    </div>
    <div class="acts">
      <a class="b round" href="/leave?year={year - 1}" aria-label={t("Jahr davor", "Year before")}><Icon name="back" size={14} /></a>
      <a class="b round" href="/leave?year={year + 1}" aria-label={t("Jahr danach", "Year after")}><Icon name="arrow" size={14} /></a>
      <button class="b q l" onclick={() => (big = "pick")}>{t("Familie und Stunden", "Family and hours")}</button>
      <button class="b l" onclick={() => (sheet = "sick")}>{t("Ich bin krank", "I am ill")}</button>
      <button class="b p l" disabled={y && !y.days} onclick={() => ((from = to = ""), (sheet = "leave"))}>{t("Frei nehmen", "Take time off")}</button>
    </div>
  </header>

  <Family bind:open={big} ondone={again} />
  {#if leave.fault}<Fault fault={leave.fault} again={leave.again} />
  {:else if !y}<div class="wait tall"></div>
  {:else}
    <section class="card">
      {#if y.days}<Beads {y} />{/if}
      <div class:gap={y.days}><Year {year} absences={all} holidays={free.value?.holidays ?? []} onpick={(d) => ((from = d), (to = ""), (sheet = "leave"))} /></div>
    </section>
    <div class="grid2">
      <section class="card">
        <h2 class="ct"><Icon name="calendar" />{t("Kommt noch", "Coming up")}<Calendar /></h2>
        {#each next as a (a.id)}
          <div class="a">
            <div>
              <b>{off(a)}</b> <span class="t2">{a.last ? span(a.first, a.last) : t(`seit ${longDay(a.first)}`, `since ${longDay(a.first)}`)}{howLong(a) && `, ${howLong(a)}`}</span>
              {#if a.closing && a.state === "asked"}<p class="says small">{t("Dein Urlaub reicht dafür nicht. Unbezahlt ist es nur mit deinem Ja, sonst wird die Zeit bezahlt.", "Your leave does not cover this. It is only unpaid with your yes, otherwise the time is paid.")}</p>
              {:else if a.closing}<p class="says small">{t("Da habt ihr zu.", "You are closed then.")}</p>
              {:else if a.state === "asked"}<p class="says small">{a.answers ? t(`Wartet auf ${a.answers}.`, `Waiting for ${a.answers}.`) : t("Wartet auf eine Antwort.", "Waiting for an answer.")} {a.course ? (a.course.file ? by(a) : t("Die Anerkennung fehlt noch.", "The recognition is still missing.")) : (a.waits ?? []).map((s) => s.says).join(" ")}</p>
              {:else if a.state === "no"}<p class="says small">{t("Das geht leider nicht.", "Sadly this does not work.")} {a.answer ?? ""}</p>
              {:else if a.wanted}<p class="says small">{t(`Gefragt ist, ob du ${span(a.wanted.first, a.wanted.last)} doch arbeiten kannst.`, `You are asked whether you can work ${span(a.wanted.first, a.wanted.last)} after all.`)} <a class="lk" href="/?wait=back-{a.id}">{t("Antworten", "Answer")}</a></p>{/if}
            </div>
            {#if a.state === "asked" && a.course && !a.course.file}<button class="b" onclick={() => (paper = a.id)}>{t("Foto zeigen", "Show a photo")}</button>
            {:else if a.state === "no"}<button class="b" onclick={() => ((from = to = ""), (sheet = "leave"))}>{t("Andere Tage", "Other days")}</button>
            {:else if a.closing && a.state === "asked"}<div class="two"><button class="b" disabled={doing.now} onclick={() => answer(a.id, true)}>{t("Ja, unbezahlt", "Yes, without pay")}</button><button class="b q" disabled={doing.now} onclick={() => answer(a.id, false)}>{t("Nein, bezahlt", "No, with pay")}</button></div>
            {:else if a.kind === "rest"}<button class="b" disabled={doing.now} onclick={rested}>{t("Wieder arbeiten", "Work again")}</button>
            {:else if a.closing}<Icon name="home" size={16} />
            {:else if !["sick", "maternity", "parental"].includes(a.kind) && !over(a)}<button class="b" disabled={doing.now} onclick={() => giveBack(a)}>{a.state === "asked" ? t("Zurückziehen", "Withdraw") : t("Doch nicht", "Cancel it")}</button>{/if}
          </div>
        {:else}<p class="mute">{t("Noch nichts geplant. Pausen tun gut, such dir etwas aus.", "Nothing planned yet. Breaks do you good, pick something.")}</p>{/each}
      </section>
      <section class="card">
        <h2 class="ct"><Icon name="past" />{t(`Bisher ${year}`, `So far in ${year}`)}{#if past.length > 8 && !whole}<button class="lk end" onclick={() => (whole = true)}>{t(`Alle ${past.length}`, `All ${past.length}`)}</button>{/if}</h2>
        {#each whole ? past : past.slice(0, 8) as a (a.id)}
          <div class="a"><div><b>{off(a)}</b> <span class="t2">{span(a.first, a.last)}{howLong(a) && `, ${howLong(a)}`}</span>{#if a.state === "no"}<p class="says small">{t("Abgesagt.", "Turned down.")} {a.answer ?? ""}</p>{/if}</div></div>
        {:else}<p class="mute">{t("Nichts bisher.", "Nothing so far.")}</p>{/each}
      </section>
      <StandIn me={me.more.id} />
    </div>
    <button class="lk more" onclick={() => (sheet = "severe")}>{file.value?.severe ? t("Mehr Urlaub wegen Schwerbehinderung", "More leave for a severe disability") : t("Schwerbehinderung? Dann steht dir mehr Urlaub zu", "A severe disability? Then you get more leave")}</button>
  {/if}
</div>
{#if sheet === "leave"}<LeaveSheet me={me.more.id} {from} {to} onclose={() => (sheet = undefined)} ondone={again} />
{:else if sheet === "sick"}<SickSheet onclose={() => (sheet = undefined)} ondone={file.again} />
{:else if sheet === "severe"}<SevereSheet now={file.value?.severe} onclose={() => (sheet = undefined)} ondone={again} />{/if}
{#if lacking}<CourseSheet a={lacking} onclose={() => (paper = "")} ondone={again} />{/if}
{#if back}<BackSheet {...back} onclose={() => (back = undefined)} ondone={again} />{/if}

<style>
  .tall {
    height: 380px;
  }
  .gap {
    margin-top: 28px;
  }
  .a {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 0;
  }
  .two {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 6px;
  }
  .more {
    padding-block: 12px;
    justify-self: start;
    font-size: var(--t-sm);
  }
  .a + .a {
    border-top: 1px solid var(--field);
  }
</style>
