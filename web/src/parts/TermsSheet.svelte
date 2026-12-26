<script lang="ts">
  // Other hours, other pay, an end or none: from a day on. The past keeps
  // what held then, and the paper for it writes itself. What changes most
  // often stands on top: the day, the pay, the hours.
  import { Doing, first, go, money, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type Act, type File, type TermsLook } from "../api.ts";
  import { contracts, dayName, iso, longDay, week, weekLetters } from "../words.ts";
  import { cents, inHours, minutesOf, typed } from "./number.ts";
  let { file, onclose, ondone }: { file: File; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const now = file.terms.at(-1), soon = new Date(new Date().getFullYear(), new Date().getMonth() + 1, 1), dec = t(",", ".");
  const before = now?.week ?? [0, 480, 480, 480, 480, 480, 0];
  let notice = $state(now?.notice ?? 0), paper = $state(!!now);
  // svelte-ignore state_referenced_locally
  const f = $state({
    since: [now ? iso(soon) : "", file.person.start ?? ""].sort().at(-1)!,
    kind: now?.kind ?? ("open" as string),
    until: now?.until ?? "",
    pay: typed(now?.pay),
    per: now?.payPer ?? ("month" as string),
    weekly: inHours(before.reduce((a, x) => a + x, 0)),
    days: week.filter((d) => before[d]),
    leave: "", // left alone it follows the days somebody works, as many weeks as before
    why: "",
  });
  // svelte-ignore state_referenced_locally
  const said = new Said(f, reads("terms", file.person.id), { fresh: false, show: { pay: typed, weekly: inHours, leave: (n: number) => String(n).replace(".", dec) } });
  /** The hours a week and its days say how long each day is, until somebody says so for a single day. */
  const of = () => `${f.weekly} ${f.days}`;
  let own = $state.raw({ of: of(), week: before });
  /** Whole minutes on every day, and together the week that was said. */
  const over = (minutes: number, days: number[]) => Array.from({ length: 7 }, (_, d) => (days.includes(d) ? Math.floor(minutes / days.length) + (days.indexOf(d) < minutes % days.length ? 1 : 0) : 0));
  const each = $derived(own.of === of() ? own.week : over(minutesOf(f.weekly), f.days));
  const sum = $derived(each.reduce((a, x) => a + x, 0));
  /** As long on one day as on the other: then the week and its days say it all. */
  const even = $derived(f.days.every((d) => Math.abs(each[d]! - (each[f.days[0]!] ?? 0)) <= 1));
  const turn = (d: number) => {
    const next = f.days.includes(d) ? f.days.filter((x) => x !== d) : week.filter((x) => x === d || f.days.includes(x));
    if (next.length) f.days = next;
  };
  /** The week day by day, as somebody put it in or as it was suggested. */
  const put = (w: number[]) => {
    f.days = week.filter((d) => w[d]);
    f.weekly = inHours(w.reduce((a, x) => a + x, 0));
    own = { of: of(), week: w };
  };
  // svelte-ignore state_referenced_locally
  let reason = $state(now?.reason ?? ""), trialTo = $state<string>();
  const ask = $derived({ person: file.person.id, since: f.since || undefined, kind: f.kind, until: f.kind === "open" ? undefined : f.until || undefined, week: each, leave: f.leave ? Number(f.leave.replace(",", ".")) : undefined, pay: cents(f.pay), payPer: f.per, notice, reason: f.kind === "open" ? undefined : reason.trim(), trialTo });
  /** What follows from it, and what would not hold, while one still types. */
  let seen = $state.raw<TermsLook>(), n = 0;
  $effect(() => {
    const q = ask, mine = ++n;
    if (!sum || (f.kind === "fixed" && !f.until)) return void (seen = undefined);
    const wait = setTimeout(() => api.lookAtTerms(q).then((v) => mine === n && (seen = v), () => mine === n && (seen = undefined)), 250);
    return () => clearTimeout(wait);
  });
  const least = $derived(seen?.leastPay && ask.pay && ask.pay < seen.leastPay && !seen.advice.some((a) => a.code === "trainee-pay") ? seen.leastPay : 0);
  /** Takes a change over into the form, where one still sees it before it holds. */
  function take(a: Act) {
    const x = a.in as Record<string, never>;
    if ("kind" in x) (f.kind = x.kind), f.kind === "open" && (f.until = reason = "");
    if ("until" in x) f.until = x.until;
    if ("trialTo" in x) trialTo = x.trialTo;
    if ("pay" in x) f.pay = typed(x.pay);
    if ("payPer" in x) f.per = x.payPer;
    if ("leave" in x) f.leave = String(x.leave).replace(".", dec);
    if ("notice" in x) notice = x.notice;
    if ("week" in x) put(x.week as number[]);
  }
  const leave = $derived(f.leave || String(seen?.terms.leave ?? now?.leave ?? "").replace(".", dec));
  /** What is seldom touched, as it stands. */
  const rest = $derived([t(contracts[f.kind]?.de ?? "", contracts[f.kind]?.en ?? ""), leave && t(`${leave} Tage Urlaub`, `${leave} days of leave`), notice ? t(`Kündigungsfrist ${notice} ${notice === 1 ? "Monat" : "Monate"}`, `${notice} ${notice === 1 ? "month" : "months"} of notice`) : t("Kündigungsfrist wie im Gesetz", "notice as the law says")].filter(Boolean).join(", "));
  const name = (d: number) => dayName(`2024-01-${String(7 + d).padStart(2, "0")}`);
  /** What the button does, in one sentence. */
  const happens = $derived.by(() => {
    if (!f.since || !sum) return "";
    const was = now?.week.reduce((a, x) => a + x, 0), money1 = (c?: number, p = f.per) => (c ? money(c) + (p === "hour" ? t(" je Stunde", " an hour") : t(" im Monat", " a month")) : "");
    const what = [
      sum !== was && (was ? t(`${inHours(sum)} statt ${inHours(was)} Stunden in der Woche`, `${inHours(sum)} instead of ${inHours(was)} hours a week`) : t(`${inHours(sum)} Stunden in der Woche`, `${inHours(sum)} hours a week`)),
      ask.pay && (ask.pay !== now?.pay || f.per !== now?.payPer) && (now?.pay ? t(`${money1(ask.pay)} statt ${money1(now.pay, now.payPer)}`, `${money1(ask.pay)} instead of ${money1(now.pay, now.payPer)}`) : money1(ask.pay)),
      now && ask.leave !== now.leave && ask.leave && t(`${f.leave} Urlaubstage`, `${f.leave} days of leave`),
    ].filter(Boolean);
    return what.length ? t(`Ab dem ${longDay(f.since)}: ${what.join(", ")}.`, `From ${longDay(f.since)}: ${what.join(", ")}.`) : now ? t(`Ab dem ${longDay(f.since)}, noch ist nichts geändert.`, `From ${longDay(f.since)}, nothing is changed yet.`) : "";
  });
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form)) || !sum) return;
      const { says } = await api.setTerms({ ...ask, why: f.why.trim() || undefined });
      tell(says || t("Eingetragen.", "Entered."), { undo: true });
      ondone();
      onclose();
      if (paper) void go("/papers/" + (await api.draftContract({ person: file.person.id, kind: now ? "change" : undefined })).id);
    }, true);
</script>

<Sheet title={now ? t(`Was gilt für ${first(file.person.name)}?`, `What holds for ${first(file.person.name)}?`) : t("Stunden und Gehalt", "Hours and pay")} {onclose}>
  <form class="stack" id="terms" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
    <Say {said} label={now ? t("Was ändert sich?", "What changes?") : undefined} hint={now ? t("Ab März 30 Stunden an vier Tagen, 2.600 Euro", "From March 30 hours on four days, 2,600 euros") : t("Ab März 30 Stunden an vier Tagen, 2.600 Euro im Monat", "From March 30 hours on four days, 2,600 euros a month")} />
    <div class="pair">
      <label class="field"><span>{t("Ab wann?", "From when?")}</span><input type="date" bind:value={f.since} min={file.person.start} required /></label>
      <label class="field"><span>{f.per === "hour" ? t("Lohn je Stunde", "Pay an hour") : t("Gehalt im Monat", "Pay a month")}</span><input inputmode="decimal" bind:value={f.pay} /></label>
      <label class="field"><span>{t("Stunden in der Woche", "Hours a week")}</span><input inputmode="decimal" bind:value={f.weekly} /></label>
      <div class="field"><span>{t("Arbeitstage", "Working days")}</span>
        <div class="wdays">{#each week as d, i (d)}<button type="button" class="d" aria-pressed={f.days.includes(d)} aria-label={name(d)} onclick={() => turn(d)}>{weekLetters[i]}</button>{/each}</div>
      </div>
    </div>
    <details open={!even}>
      <summary>{even ? t("Jeden Tag gleich lang", "Every day the same length") : t("Nicht jeden Tag gleich lang", "Not every day the same length")}</summary>
      <div class="wk">{#each week as d, i (d)}<label><small>{weekLetters[i]}</small><input class="in" inputmode="decimal" value={inHours(each[d]!)} placeholder="0" onchange={(e) => put(each.with(d, minutesOf(e.currentTarget.value)))} /></label>{/each}</div>
    </details>
    <details open={!now || f.kind !== now.kind}>
      <summary>{rest}</summary>
      <div class="pair">
        <label class="field"><span>{t("Vertrag", "Contract")}</span><select bind:value={f.kind}>{#each Object.entries(contracts) as [k, w] (k)}<option value={k}>{t(w.de, w.en)}</option>{/each}</select></label>
        <div class="field"><span>{t("Bezahlt wird", "Paid")}</span><div class="seg" role="radiogroup" aria-label={t("Bezahlt wird", "Paid")}><button type="button" role="radio" aria-checked={f.per === "month"} onclick={() => (f.per = "month")}>{t("im Monat", "monthly")}</button><button type="button" role="radio" aria-checked={f.per === "hour"} onclick={() => (f.per = "hour")}>{t("je Stunde", "hourly")}</button></div></div>
        <label class="field"><span>{t("Urlaubstage im Jahr", "Days of leave a year")}</span><input inputmode="decimal" bind:value={() => leave, (v) => (f.leave = v)} /></label>
        <label class="field"><span>{t("Kündigungsfrist", "Notice")}</span><select bind:value={notice}><option value={0}>{t("wie im Gesetz", "as the law says")}</option>{#each [1, 2, 3, 4, 6] as n (n)}<option value={n}>{n === 1 ? t("1 Monat zum Monatsende", "1 month to the end of a month") : t(`${n} Monate zum Monatsende`, `${n} months to the end of a month`)}</option>{/each}</select></label>
        {#if f.kind !== "open"}<label class="field"><span>{t("Endet am", "Ends on")}</span><input type="date" bind:value={f.until} min={f.since} required={f.kind === "fixed"} /></label>{/if}
        {#if f.until && !["open", "trainee", "intern"].includes(f.kind)}<label class="field"><span>{t("Gibt es einen Grund für das Ende?", "Is there a reason for the end?")}</span><input bind:value={reason} placeholder={t("Zum Beispiel Vertretung für Mia", "Such as standing in for Mia")} /></label>{/if}
      </div>
    </details>
    <label class="field"><span>{t("Warum? Steht nur in der Akte.", "Why? It stands in the file only.")}</span><input bind:value={f.why} /></label>
    <label class="check"><input type="checkbox" bind:checked={paper} /><span>{t("Danach gleich das Schreiben dazu ansehen", "Look at the paper for it right after")}</span></label>
    <div class="found" aria-live="polite">
      {#if seen?.says || happens}<p class="says">{seen?.says || happens}</p>{/if}
      {#each seen?.advice ?? [] as a (a.code)}
        <div class="adv">
          <b>{a.title}</b>
          <p class="says small">{a.why}</p>
          <div class="acts"><button type="button" class="b p" onclick={() => take(a.do)}>{a.do.label}</button>{#if a.other}{@const o = a.other}<button type="button" class="b" onclick={() => take(o)}>{o.label}</button>{/if}</div>
        </div>
      {/each}
      {#if least}
        <div class="adv">
          <b>{t(`Ab dem ${longDay(f.since)} sind mindestens ${money(least)} nötig`, `From ${longDay(f.since)} it takes at least ${money(least)}`)}</b>
          <p class="says small">{f.kind === "trainee" ? t("So viel gibt es in diesem Ausbildungsjahr mindestens.", "That is the least for this year of an apprenticeship.") : f.per === "hour" ? t("Das ist der Mindestlohn für eine Stunde.", "That is the minimum wage for an hour.") : t("Das ist der Mindestlohn für diese Stunden.", "That is the minimum wage for these hours.")}</p>
          <div class="acts"><button type="button" class="b p" onclick={() => (f.pay = typed(least))}>{t(`Auf ${money(least)} anheben`, `Raise to ${money(least)}`)}</button></div>
        </div>
      {/if}
      {#if seen?.terms.trialTo && seen.terms.trialTo >= f.since && !seen.advice.some((a) => a.code === "trial")}<p class="mute small">{t(`Die Probezeit geht bis ${longDay(seen.terms.trialTo)}.`, `The trial period runs until ${longDay(seen.terms.trialTo)}.`)}</p>{/if}
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="terms" disabled={doing.now || !sum}>{paper ? t("Eintragen und Schreiben ansehen", "Enter it and see the paper") : t("Eintragen", "Enter it")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .found {
    display: grid;
    align-content: start;
    gap: 10px;
    min-height: 8em; /* what follows from it stands below all fields, so none of them moves */
  }
  .adv {
    display: grid;
    gap: 8px;
    padding: 14px;
    border-radius: 14px;
    background: var(--field);
  }
  details[open] > summary {
    margin-bottom: 8px;
  }
  .wk {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 6px;
  }
  .wk label {
    display: grid;
    gap: 4px;
    justify-items: center;
  }
  .wk .in {
    padding: 8px 2px;
    text-align: center;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
