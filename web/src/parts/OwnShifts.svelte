<script lang="ts">
  // One's own shifts: the next ones with who else is there, a way out when
  // one does not work, and what colleagues have to give.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type MyShifts, type Shift } from "../api.ts";
  import { cannotOn, list, soon, times, upper } from "../plan.ts";
  import { dayName, longDay, monday, week } from "../words.ts";
  import Calendar from "./Calendar.svelte";
  import DayBar, { axis } from "./DayBar.svelte";
  import SickSheet from "./SickSheet.svelte";
  import TimesSheet from "./TimesSheet.svelte";
  let { v, again }: { v: MyShifts; again: () => Promise<void> } = $props();
  type Mine = MyShifts["shifts"][number];
  const range = $derived(axis([...v.shifts, ...v.free], [360, 1080]));
  const weeks = $derived([...Map.groupBy(v.shifts, (s) => monday(s.day))]);
  let giving = $state.raw<Mine>(), edit = $state(false), sick = $state(false), trades = $state.raw<Shift[]>(), none = $state("");
  const open = (s: Mine) => {
    giving = s;
    trades = undefined;
    none = "";
    void api.getShifts({ swap: s.id }).then((x) => ((trades = x.trades ?? []), (none = x.trades?.length ? "" : (x.says ?? ""))), () => (trades = []));
  };
  const doing = new Doing(), taking = new Doing();
  const offer = (s: Mine, back: boolean) =>
    doing.do(async () => {
      await api.offerShift({ shift: s.id, back });
      tell(back ? t("Du behältst die Schicht.", "You keep the shift.") : t("Angeboten. Bis jemand zusagt, bleibt es deine.", "Offered. Until somebody says yes it stays yours."));
      giving = undefined;
      await again();
    }, true);
  const swap = (s: Mine, o: Shift) =>
    doing.do(async () => {
      await api.offerShift({ shift: s.id, for: o.id });
      tell(t(`${list([o.name ?? ""])} ist gefragt. Bis dahin bleibt es deine Schicht.`, `${list([o.name ?? ""])} is asked. Until then it stays your shift.`));
      giving = undefined;
      await again();
    }, true);
  const take = (id: string) =>
    taking.do(async () => {
      const s = await api.takeShift({ shift: id });
      tell(s.wish ? t("Danke! Deine Leitung sagt noch Ja oder Nein.", "Thank you! Your lead still says yes or no.") : t("Danke! Die Schicht ist deine.", "Thank you! The shift is yours."));
      await again();
    }, true);
  const unwish = (id: string) => taking.do(async () => (await api.passShift({ shift: id }), tell(t("Zurückgenommen.", "Taken back.")), again()), true);
  const wd = (d: number) => dayName(`2024-01-${String(7 + d).padStart(2, "0")}`);
  const nots = $derived([...week.map((d) => [wd(d), cannotOn(v.cannot, d)] as const), ...v.cannot.filter((b) => b.day).map((b) => [`${dayName(b.day!)}, ${longDay(b.day!)}`, cannotOn([b], b.weekday, b.day!)] as const)].filter(([, w]) => w));
</script>

<div class="cols">
  <section class="card">
    <h2 class="ct"><Icon name="calendar" />{t("Deine Schichten", "Your shifts")}<Calendar /></h2>
    {#each weeks as [m, l], i (m)}
      {#if i}<p class="wk">{t(`Woche ab ${longDay(m)}`, `Week of ${longDay(m)}`)}</p>{/if}
      <ul>
        {#each l as s (s.id)}
          <li>
            <span class="d"><b>{dayName(s.day, "short")}</b> <small>{+s.day.slice(8)}.</small></span>
            <span class="p"><span class="line"><b>{times(s)}</b><small>{s.swap ? t("Tausch angefragt", "swap asked for") : s.with.length ? t(`mit ${list(s.with)}`, `with ${list(s.with)}`) : t("allein", "on your own")}</small></span><DayBar work={[s]} {range} height={8} /></span>
            <button class="b" disabled={doing.now} aria-label={s.offered || s.swap ? t(`${dayName(s.day)} doch behalten`, `${dayName(s.day)}: keep it`) : t(`${dayName(s.day)}, ${longDay(s.day)}: geht nicht`, `${dayName(s.day)}, ${longDay(s.day)}: I cannot`)} onclick={() => (s.offered || s.swap ? offer(s, true) : open(s))}>{s.offered || s.swap ? t("Doch behalten", "Keep it") : t("Geht nicht", "I cannot")}</button>
          </li>
        {/each}
      </ul>
    {:else}<p class="says">{v.to ? t(`Bis ${longDay(v.to)} bist du nicht eingeplant.`, `You are not planned until ${longDay(v.to)}.`) : t("Es ist noch kein Plan draußen. Sobald es einen gibt, bekommst du eine Mail.", "No plan is out yet. As soon as there is one you get a mail.")}</p>{/each}
    {#if v.shifts.length && v.to}<p class="small mute">{t(`Der Plan steht bis ${longDay(v.to)}.`, `The plan is set until ${longDay(v.to)}.`)}</p>{/if}
    {#if v.next}<p class="small mute">{v.next}</p>{/if}
  </section>

  <div class="stack">
    {#if v.free.length}
      <section class="card">
        <h2 class="ct"><Icon name="plus" />{t("Du könntest übernehmen", "You could take")}</h2>
        {#if taking.fault}<Fault fault={taking.fault} small />{/if}
        <ul>
          {#each v.free as s (s.id)}
            <li><span class="p"><span class="line"><b>{upper(soon(s.day).replace(/^(am|on) /, ""))}</b><small>{times(s)}{s.wish ? t(", wartet auf ein Ja", ", waiting for a yes") : s.name ? t(`, von ${list([s.name])}`, `, from ${list([s.name])}`) : ""}</small></span><DayBar work={[s]} {range} height={8} idea /></span><button class="b" disabled={taking.now} onclick={() => (s.wish ? unwish(s.id) : take(s.id))}>{s.wish ? t("Doch nicht", "Rather not") : t("Ich nehme sie", "I take it")}</button></li>
          {/each}
        </ul>
      </section>
    {/if}
    <section class="card">
      <h2 class="ct"><Icon name="clock" />{t("Wann es bei dir nicht geht", "When it does not work for you")}</h2>
      <p class="says">{nots.length ? nots.map(([d, w]) => `${d} ${w}`).join("; ") + "." : t("Der Plan weiß von nichts. Musst du dienstags um zwei weg, sag es hier einmal.", "The plan knows of nothing. If you have to leave at two on Tuesdays, say it here once.")}</p>
      {#if v.notAlone}<p class="says">{t("In einer Schicht bist du nie allein, es ist immer jemand dabei.", "You are never alone in a shift, somebody is always there with you.")}</p>{/if}
      <div class="acts gap"><button class="b l" onclick={() => (edit = true)}>{nots.length ? t("Ändern", "Change") : t("Zeiten sagen", "Say when")}</button></div>
    </section>
  </div>
</div>

{#if giving}
  <Sheet title={t("Du kannst nicht?", "You cannot make it?")} onclose={() => (giving = undefined)}>
    <div class="stack">
      <p class="t-title">{upper(soon(giving.day).replace(/^(am|on) /, ""))}, {times(giving)}</p>
      <p class="says">{v.swaps === "lead" ? t("Ich biete die Schicht allen an, die sie nehmen können. Sagt jemand zu, entscheidet deine Leitung. Bis dahin bleibt es deine Schicht.", "I offer the shift to everybody who can take it. Once somebody says yes, your lead decides. Until then it stays yours.") : t("Ich biete die Schicht allen an, die sie nehmen können. Wer zuerst zusagt, hat sie, und deine Leitung erfährt es. Bis dahin bleibt es deine Schicht.", "I offer the shift to everybody who can take it. The first yes gets it, and your lead hears of it. Until then it stays yours.")}</p>
      {#if trades?.length}
        <section>
          <h3>{t("Oder tauschen gegen eine von diesen", "Or swap it for one of these")}</h3>
          <div class="rows">
            {#each trades.slice(0, 5) as o (o.id)}<button class="row" disabled={doing.now} onclick={() => swap(giving!, o)}><Avatar name={o.name ?? "?"} size={32} /><span class="mid"><b>{o.name}</b><small>{upper(soon(o.day).replace(/^(am|on) /, ""))}, {times(o)}</small></span><Icon name="arrow" size={13} /></button>{/each}
          </div>
        </section>
      {:else if none}<p class="says">{none}</p>{/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      <p class="says small">{t("Bist du krank, dann melde dich krank. Die Schicht wird dann von selbst frei, und du musst niemanden fragen.", "If you are ill, say so. Your shift opens by itself then, and you need not ask anybody.")} <button class="lk" onclick={() => ((sick = true), (giving = undefined))}>{t("Krank melden", "Say I am ill")}</button></p>
    </div>
    {#snippet foot()}
      <button class="b p l" disabled={doing.now} onclick={() => offer(giving!, false)}>{t("Anderen anbieten", "Offer it to others")}</button>
      <button class="b q l" onclick={() => (giving = undefined)}>{t("Doch behalten", "Keep it")}</button>
    {/snippet}
  </Sheet>
{/if}
{#if edit}<TimesSheet times={v.cannot} onclose={() => (edit = false)} ondone={again} />{/if}
{#if sick}<SickSheet onclose={() => (sick = false)} ondone={again} />{/if}

<style>
  ul {
    display: grid;
    gap: 14px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .d {
    width: 3.625rem;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .p {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 7px;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0 12px;
    font-variant-numeric: tabular-nums;
  }
  .line b {
    font-weight: 600;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
  }
  .wk {
    margin: 20px 0 12px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  ul + .small {
    margin-top: 18px;
  }
  .gap {
    margin-top: 16px;
  }
  h3 {
    margin-bottom: 4px;
  }
  .mid {
    display: grid;
  }
  .mid b {
    font-weight: 500;
  }
  .lk {
    padding: 0;
    border: 0;
    background: none;
  }
  @media (max-width: 45em) {
    li {
      gap: 10px;
    }
    .d {
      width: 2.75rem;
    }
    li .b {
      min-height: 44px;
    }
  }
  @media (max-width: 22em) {
    li {
      flex-wrap: wrap;
    }
    .p {
      flex-basis: 60%;
    }
  }
</style>
