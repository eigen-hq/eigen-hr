<script lang="ts">
  // Other hours: the week as bars, a day off with one press on it, and at
  // once what it means for pay and leave and which right it is.
  import { data, Doing, money, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type HoursLook } from "../../api.ts";
  import { addMonths, dayName, days, iso, longDay, week as order, weekLetters } from "../../words.ts";
  let { person, name = "", onclose, ondone }: { person?: string; name?: string; onclose: () => void; ondone: () => void } = $props();
  const file = data(() => api.getPerson({ person }), ["terms"]);
  const today = iso(new Date());
  let since = $state(addMonths(today, 4).slice(0, 8) + "01"), until = $state(""), forTime = $state(false), note = $state("");
  let plan = $state<number[]>([]);
  $effect(() => {
    const now = file.value?.terms.findLast((x) => x.since <= today) ?? file.value?.terms[0];
    if (now && !plan.length) plan = [...now.week];
  });
  const all = $derived(plan.reduce((a, m) => a + m, 0)), n = $derived(plan.filter(Boolean).length), hours = $derived(all / 60);
  // Hours more or less go over all days alike, a day off takes its hours with it.
  function spread(to: number) {
    const even = plan.some((m) => m && m + Math.floor((to - all) / n) < 60);
    let rest = even ? to : to - all;
    const each = Math.floor(rest / n);
    rest -= each * n;
    plan = plan.map((m) => (m ? (even ? 0 : m) + each : 0));
    plan[order.find((d) => plan[d])!]! += rest;
  }
  const toggle = (d: number) => (plan[d] = plan[d] ? 0 : Math.round(all / n));
  const h = (m: number) => (m / 60).toFixed(m % 60 ? 1 : 0).replace(".", t(",", "."));
  let seen = $state.raw<HoursLook>(), nr = 0;
  const doing = new Doing(), looking = new Doing();
  const ask = $derived({ person, since, until: forTime ? until || undefined : undefined, week: plan });
  const same = $derived(!!file.value && plan.join() === (file.value.terms.findLast((x) => x.since <= since)?.week ?? []).join());
  $effect(() => {
    const q = ask;
    if (!n || !since || same || (forTime && !until)) return void ((seen = undefined), (looking.fault = undefined));
    const mine = ++nr;
    const wait = setTimeout(() => api.lookAtHours(q).then(
      (v) => mine === nr && ((seen = v), (looking.fault = undefined)),
      (e) => mine === nr && ((seen = undefined), (looking.fault = e)),
    ), 200);
    return () => clearTimeout(wait);
  });
  const save = () =>
    doing.do(async () => {
      if (seen?.open) await api.takeWishBack({ id: seen.open.id });
      const w = await api.askHours({ ...ask, note: note.trim() || undefined });
      tell(t(`Gefragt. Eine Antwort kommt bis zum ${longDay(w.answerBy)}.`, `Asked. An answer comes by ${longDay(w.answerBy)}.`), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={name ? t(`Andere Stunden für ${name}`, `Other hours for ${name}`) : t("Wie möchtest du arbeiten?", "How would you like to work?")} {onclose}>
  <div class="stack">
    <div class="top">
      <button type="button" class="b round big" aria-label={t("Eine Stunde weniger", "One hour less")} disabled={hours <= n} onclick={() => spread((Math.ceil(hours) - 1) * 60)}>−</button>
      <p class="t-num" aria-live="polite">{h(all)} <span>{t("Stunden in der Woche", "hours a week")}</span></p>
      <button type="button" class="b round big" aria-label={t("Eine Stunde mehr", "One hour more")} disabled={hours >= 48} onclick={() => spread((Math.floor(hours) + 1) * 60)}>+</button>
    </div>
    <div class="wk" role="group" aria-label={t("An welchen Tagen?", "On which days?")}>
      {#each order.filter((d) => d !== 0 || plan[0]) as d (d)}
        <button type="button" aria-pressed={!!plan[d]} aria-label="{weekLetters[order.indexOf(d)]} {plan[d] ? `${h(plan[d]!)} h` : t("frei", "off")}, {dayName(`2024-01-0${d === 0 ? 7 : d}`)}" disabled={!!plan[d] && n === 1} onclick={() => toggle(d)}>
          <span class="bar"><i style:height="{plan[d] ? Math.max(14, (plan[d]! / 600) * 100) : 0}%"></i></span>
          <b>{weekLetters[order.indexOf(d)]}</b><small>{plan[d] ? `${h(plan[d]!)} h` : t("frei", "off")}</small>
        </button>
      {/each}
    </div>
    <div class="pair">
      <label class="field"><span>{t("Ab wann?", "From when?")}</span><input type="date" bind:value={since} min={today} /></label>
      {#if forTime}<label class="field"><span>{t("Bis wann?", "Until when?")}</span><input type="date" bind:value={until} min={since} /></label>{/if}
    </div>
    <label class="check"><input type="checkbox" bind:checked={forTime} onchange={() => (until ||= addMonths(since, 12))} /><span>{t("Nur für eine Zeit, danach wieder wie jetzt", "Only for a time, then as now again")}</span></label>
    <div class="out" aria-live="polite">
      {#if looking.fault}<Fault fault={looking.fault} small />
      {:else if seen}
        <dl>
          {#if seen.pay}<div><dt>{t("Gehalt im Monat", "Pay a month")}</dt><dd>{money(seen.pay)}{#if seen.pay !== seen.payWas}<small>{t(`jetzt ${money(seen.payWas!)}`, `now ${money(seen.payWas!)}`)}</small>{/if}</dd></div>{/if}
          <div><dt>{t("Urlaub im Jahr", "Leave a year")}</dt><dd>{days(seen.leave)}{#if seen.leave !== seen.leaveWas}<small>{t(`jetzt ${days(seen.leaveWas)}, dafür weniger Arbeitstage`, `now ${days(seen.leaveWas)}, with fewer working days`)}</small>{/if}</dd></div>
        </dl>
        <p class="says">{seen.says}</p>
        <input class="in" bind:value={note} placeholder={t("Ein Satz dazu, wenn du magst", "A sentence with it, if you like")} aria-label={t("Ein Satz dazu", "A sentence with it")} />
      {:else if same}<p class="mute">{t("So arbeitest du jetzt. Ändere die Stunden, oder tipp einen Tag an, den du frei haben möchtest.", "This is how you work now. Change the hours, or press a day you would like off.")}</p>{/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!seen || doing.now} onclick={save}>{seen?.open ? t("Zurücknehmen und neu fragen", "Take it back and ask anew") : t("Fragen", "Ask")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .top p {
    text-align: center;
  }
  .top span {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
    letter-spacing: 0;
  }
  .big {
    width: 2.75rem;
    height: 44px;
    font-size: 1.25rem;
  }
  .wk {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: 1fr;
    gap: 6px;
  }
  .wk button {
    display: grid;
    justify-items: center;
    gap: 2px;
    padding: 8px 0;
    border: 0;
    border-radius: var(--r-md);
    background: none;
  }
  .wk button:not(:disabled):hover {
    background: var(--tint-ink);
  }
  .bar {
    display: flex;
    align-items: end;
    width: 100%;
    max-width: 44px;
    height: 84px;
    margin-bottom: 6px;
    border-radius: 9px;
    background: var(--field);
    overflow: hidden;
  }
  .bar i {
    width: 100%;
    border-radius: 9px;
    background: var(--light);
    transition: height var(--d2) var(--ease);
  }
  .wk b {
    font-weight: 500;
  }
  .wk small {
    color: var(--t2);
    font-size: var(--t-cap);
    font-variant-numeric: tabular-nums;
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 32px;
  }
  dt {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  dd {
    font-size: var(--t-title);
    font-weight: 600;
  }
  dd small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  .out {
    display: grid;
    gap: 12px;
    min-height: 150px;
    align-content: start;
  }
</style>
