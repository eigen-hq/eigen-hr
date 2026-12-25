<script lang="ts">
  // My time off: the year as days, what is left, and what is coming.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, Doing, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Absence } from "../api.ts";
  import Beads from "../parts/Beads.svelte";
  import Family, { type Sheets } from "../parts/family/Family.svelte";
  import LeaveSheet from "../parts/LeaveSheet.svelte";
  import SickSheet from "../parts/SickSheet.svelte";
  import Year from "../parts/Year.svelte";
  import { days, iso, kind, longDay, snag, span } from "../words.ts";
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
  const past = $derived(all.filter((a) => !next.includes(a) && a.state !== "gone" && a.first.slice(0, 4) === String(year)));
  let sheet = $state<"leave" | "sick">(), from = $state(""), to = $state("");
  // A reminder leads right to the sheet it is about.
  const plan = at.query.get("plan");
  let big = $state<Sheets | undefined>(plan === "parental" || plan === "hours" ? plan : undefined);
  const again = () => (leave.again(), file.again());
  const rested = () => doing.do(async () => (await api.childLost({ works: true }), again()));
  const doing = new Doing();
  const drop = (id: string) => doing.do(async () => (await api.cancelAbsence({ id }), tell(t("Zurückgenommen. Die Tage sind wieder frei.", "Taken back. The days are free again."), { undo: true }), file.again(), leave.again()));
  const left = $derived(y ? Math.max(0, y.left - y.asked) : 0);
</script>

<div class="page">
  <header class="head headrow">
    <div>
      <p class="eyebrow">{t(`Dein Urlaub ${year}`, `Your leave in ${year}`)}</p>
      <h1 class="headline">{!y ? " " : !y.days ? t("Hier steht bald dein Urlaub.", "Your leave will stand here soon.") : y.unsure ? t(`Höchstens noch ${days(left)}.`, `At most ${days(left)} left.`) : left ? t(`Noch ${days(left)} frei.`, `${days(left)} still free.`) : t("Alles verplant.", "All planned.")}</h1>
      {#if y && !y.days}<p class="lead">{t("Sobald dein erster Tag und deine Stunden eingetragen sind, rechne ich ihn aus.", "I work it out as soon as your first day and hours are entered.")}</p>
      {:else if y?.unsure}<p class="lead">{t("Was du vor dieser App schon genommen hast, fehlt noch. Fragen kannst du trotzdem, dann entscheidet ein Mensch.", "What you took before this app is still missing. You can ask all the same, a person then decides.")}</p>
      {:else if y?.lapses && y.carried}<p class="lead">{t(`${days(y.carried)} aus dem letzten Jahr verfallen am ${longDay(y.lapses)}. Nimm die zuerst.`, `${days(y.carried)} from last year lapse on ${longDay(y.lapses)}. Take those first.`)}</p>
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
        <h2 class="ct"><Icon name="calendar" />{t("Kommt noch", "Coming up")}</h2>
        {#each next as a (a.id)}
          <div class="a">
            <div>
              <b>{kind(a.kind)}</b> <span class="t2">{a.last ? span(a.first, a.last) : t(`seit ${longDay(a.first)}`, `since ${longDay(a.first)}`)}{a.days ? `, ${days(a.days)}` : ""}</span>
              {#if a.state === "asked"}<p class="says small">{t("Wartet auf eine Antwort.", "Waiting for an answer.")} {(a.waits ?? []).map(snag).join(" ")}</p>
              {:else if a.state === "no"}<p class="says small">{t("Das geht leider nicht.", "Sadly this does not work.")} {a.answer ?? ""}</p>{/if}
            </div>
            {#if a.state === "no"}<button class="b" onclick={() => ((from = to = ""), (sheet = "leave"))}>{t("Andere Tage", "Other days")}</button>
            {:else if a.kind === "rest"}<button class="b" disabled={doing.now} onclick={rested}>{t("Wieder arbeiten", "Work again")}</button>
            {:else if !["sick", "maternity", "parental"].includes(a.kind)}<button class="b" disabled={doing.now} onclick={() => drop(a.id)}>{a.state === "asked" ? t("Zurückziehen", "Withdraw") : t("Doch nicht", "Cancel it")}</button>{/if}
          </div>
        {:else}<p class="mute">{t("Noch nichts geplant. Pausen tun gut, such dir etwas aus.", "Nothing planned yet. Breaks do you good, pick something.")}</p>{/each}
      </section>
      <section class="card">
        <h2 class="ct"><Icon name="past" />{t(`Bisher ${year}`, `So far in ${year}`)}</h2>
        {#each past.slice(0, 8) as a (a.id)}
          <div class="a"><div><b>{kind(a.kind)}</b> <span class="t2">{span(a.first, a.last)}{a.days ? `, ${days(a.days)}` : ""}</span>{#if a.state === "no"}<p class="says small">{t("Abgesagt.", "Turned down.")} {a.answer ?? ""}</p>{/if}</div></div>
        {:else}<p class="mute">{t("Nichts bisher.", "Nothing so far.")}</p>{/each}
      </section>
    </div>
  {/if}
</div>
{#if sheet === "leave"}<LeaveSheet me={me.more.id} {from} {to} onclose={() => (sheet = undefined)} ondone={again} />
{:else if sheet === "sick"}<SickSheet onclose={() => (sheet = undefined)} ondone={file.again} />{/if}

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
  .a + .a {
    border-top: 1px solid var(--field);
  }
</style>
