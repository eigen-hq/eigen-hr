<script lang="ts">
  // How an hours account came about: what someone brought along, then every
  // month as light, up or down, each opening to its days. What stands here
  // adds up to the balance, always.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first, Said, t, tell, type Me } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type Day, type HoursAccount } from "../api.ts";
  import { account, add, dayName, hours, iso, kind, longDay, monday, monthName } from "../words.ts";
  import DaySheet from "./DaySheet.svelte";
  import { inHours, minutesOf } from "./number.ts";
  import Waiting from "./Waiting.svelte";
  let { me, person, onclose, ondone }: { me: Me; person?: string; onclose: () => void; ondone: () => void } = $props();
  const tables = ["days", "absences", "extras", "corrections", "months", "people", "terms"];
  const all = data(() => api.getHoursAccount({ person }), tables);
  const a = $derived(all.value);
  const mine = $derived(!person || person === me.more.id), name = $derived(first(a?.name ?? ""));
  const today = iso(new Date());

  let at = $state<string>();
  const month = $derived(a?.months.find((m) => m.month === at) ?? a?.months.findLast((m) => m.moves) ?? a?.months.at(-1));
  const top = $derived(Math.max(60, ...(a?.months ?? []).map((m) => m.moves))), low = $derived(Math.max(0, ...(a?.months ?? []).map((m) => -m.moves)));
  const moved = $derived((a?.months ?? []).reduce((n, m) => n + m.moves, 0));
  const end = (m: string) => add(add(m.slice(0, 8) + "01", 32).slice(0, 8) + "01", -1);
  const days = data(async () => (month && month.month <= today ? (await api.getDays({ person, from: month.month, to: end(month.month) < today ? end(month.month) : today })).days : []), tables);
  const moves = $derived((days.value ?? []).filter((d) => d.moves));
  const even = $derived((days.value ?? []).filter((d) => !d.moves && d.state === "done").length);
  const open = $derived((days.value ?? []).find((d) => d.state === "open" && d.day < today));
  const most = $derived(Math.max(60, ...moves.map((d) => Math.abs(d.moves))));
  const again = () => (all.again(), days.again(), ondone());
  let day = $state.raw<Day>();
  // The newest months are what one looks for.
  const newest = (el: HTMLElement) => void (el.scrollLeft = el.scrollWidth);

  // Who looks after people puts it right, or pays hours out.
  let doingIt = $state<"fix" | "pay">(), said = $state.raw<Said<typeof f>>();
  const f = $state({ minutes: "", more: true, day: today, why: "" });
  const doing = new Doing();
  const minutes = $derived(minutesOf(f.minutes));
  const begin = (what: "fix" | "pay", x: HoursAccount) => {
    doingIt = what;
    Object.assign(f, { minutes: what === "pay" ? hours(x.advice?.kind === "pay" ? x.advice.minutes : Math.max(60, Math.floor(x.balance / 120) * 60)).replace(" h", "") : "", more: true, day: today, why: "" });
    said = what === "fix" ? new Said(f, reads("fix"), { fresh: false, show: { minutes: inHours } }) : undefined;
  };
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await (said?.ready(form) ?? form.reportValidity())) || !minutes) return;
      if (doingIt === "fix") await api.correctHours({ person: person!, day: f.day, minutes: f.more ? minutes : -minutes, why: f.why.trim() });
      else await api.keepExtra({ person: person!, month: a!.payMonth!.slice(0, 7), title: t("Überstunden", "Overtime"), minutes });
      tell(doingIt === "fix" ? t(`Steht auf dem Konto. ${name} liest den Grund.`, `It is on the account. ${name} reads the reason.`) : t(`Geht mit dem Lohn für ${monthName(a!.payMonth!)} raus.`, `Goes out with the pay for ${monthName(a!.payMonth!)}.`), { undo: true });
      at = undefined;
      doingIt = undefined;
      again();
    }, true);
</script>

{#snippet form(a: HoursAccount)}
  <form class="stack" id="fix" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
    {#if said}<Say {said} label={t("Was stimmt nicht?", "What is not right?")} hint={t("3,5 Stunden dazu am Sonntag, die Inventur hat gefehlt", "3.5 hours more on Sunday, the stocktaking was missing")} />
    {:else}<h3>{t("Wie viel soll ausgezahlt werden?", "How much is paid out?")}</h3>{/if}
    <div class="pair">
      <!-- svelte-ignore a11y_autofocus -->
      <label class="field"><span>{t("Stunden", "Hours")}</span><input bind:value={f.minutes} autofocus={!said} required inputmode="decimal" /></label>
      {#if doingIt === "fix"}
        <div class="field"><span>{t("Dazu oder weg?", "Add or take off?")}</span><div class="seg" role="radiogroup" aria-label={t("Dazu oder weg?", "Add or take off?")}><button type="button" role="radio" aria-checked={f.more} onclick={() => (f.more = true)}>{t("Dazu", "Add")}</button><button type="button" role="radio" aria-checked={!f.more} onclick={() => (f.more = false)}>{t("Weg", "Take off")}</button></div></div>
        <label class="field"><span>{t("Welcher Tag?", "Which day?")}</span><input type="date" max={today} bind:value={f.day} required /></label>
      {/if}
    </div>
    {#if doingIt === "fix"}<label class="field"><span>{t(`Warum? ${name} liest das.`, `Why? ${name} reads this.`)}</span><input bind:value={f.why} required /></label>{/if}
    <p class="says small then">{doingIt === "fix" ? "" : t(`Es geht mit dem Lohn für ${monthName(a.payMonth!)} raus und ist sofort vom Konto weg. `, `It goes out with the pay for ${monthName(a.payMonth!)} and leaves the account at once. `)}{minutes ? t(`Danach steht das Konto bei ${account(a.balance + (doingIt === "fix" && f.more ? minutes : -minutes))}.`, `The account then stands at ${account(a.balance + (doingIt === "fix" && f.more ? minutes : -minutes))}.`) : ""}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
{/snippet}
{#snippet acts()}
  {#if doingIt}
    <button class="b p l" form="fix" disabled={doing.now}>{doingIt === "fix" ? t("Aufs Konto eintragen", "Enter it on the account") : t("Mit dem Lohn auszahlen", "Pay out with the wages")}</button><button class="b q l" onclick={() => (doingIt = undefined)}>{t("Zurück", "Back")}</button>
  {:else if a}
    <button class="b l" onclick={() => begin("fix", a!)}><Icon name="write" size={14} />{t("Richtigstellen", "Put it right")}</button>
    {#if !a.hourly && a.balance > 0}<button class="b l" onclick={() => begin("pay", a!)}><Icon name="card" size={14} />{t("Stunden auszahlen", "Pay hours out")}</button>{/if}
  {/if}
{/snippet}

{#if day}<DaySheet {day} {person} hr={!!me.more.hr} onclose={() => (day = undefined)} ondone={again} />
{:else}
  <Sheet title={mine ? t("Dein Zeitkonto", "Your time account") : t(`Zeitkonto von ${name}`, `Time account of ${name}`)} wide {onclose} foot={a?.payMonth ? acts : undefined}>
    {#if all.fault}<Fault fault={all.fault} again={all.again} />
    {:else if !a}<div class="wait tall"></div>
    {:else}
      <div class="stack">
        <div>
          <p class="t-num big">{account(a.balance)}</p>
          <p class="says">
            {#if a.hourly}{mine ? t("Du wirst nach Stunden bezahlt. Jede Stunde kommt mit ihrem Monat aufs Gehalt, darum bleibt hier alles, wie es ist.", "You are paid by the hour. Every hour is paid with its month, so nothing moves here.") : t(`${name} wird nach Stunden bezahlt. Jede Stunde kommt mit ihrem Monat aufs Gehalt, darum bewegt sich das Konto nicht.`, `${name} is paid by the hour. Every hour is paid with its month, so the account does not move.`)}
            {:else if !a.months.length && !a.before}{t("Hier steht noch nichts. Sobald der erste Tag zählt, siehst du hier jede Stunde mehr oder weniger.", "Nothing stands here yet. Once the first day counts, you see every hour more or less here.")}
            {:else}{a.before ? t(`${account(a.before)} von vorher und ${account(moved)} seit dem ${longDay(a.since!)}.`, `${account(a.before)} from before and ${account(moved)} since ${longDay(a.since!)}.`) : a.since ? t(`Alles seit dem ${longDay(a.since)}.`, `All of it since ${longDay(a.since)}.`) : ""}{a.planned ? t(` ${hours(a.planned)} davon sind schon für freie Tage verplant.`, ` ${hours(a.planned)} of it are planned for days off already.`) : ""}{/if}
          </p>
        </div>
        {#if a.suggest && !doingIt}<Waiting waits={[a.suggest]} {again} />{/if}

        {#if doingIt}{@render form(a)}
        {:else if a.months.length && (moved || a.months.some((m) => m.moves))}
          <div class="strip" use:newest style:--up={top} style:--down={low}>
            {#if a.before}<div class="m before"><span class="pic"></span><small>{t("vorher", "before")}</small><b>{account(a.before).replace(" h", "")}</b></div>{/if}
            {#each a.months as m, i (m.month)}
              <button class="m" class:on={m === month} aria-pressed={m === month} onclick={() => (at = m.month)}>
                <span class="pic"><i class:minus={m.moves < 0} style:--n={Math.abs(m.moves)} style:--i={i}></i></span>
                <small>{monthName(m.month, "short")}</small><b>{account(m.moves).replace(" h", "")}</b>
              </button>
            {/each}
          </div>
        {/if}

        {#if month && !doingIt}
          <section class="month" aria-live="polite">
            <h3>{monthName(month.month)} {month.month.slice(0, 4)}<span>{account(month.moves)}</span></h3>
            <p class="says small">{a.hourly ? t(`${hours(month.worked)} gearbeitet.`, `${hours(month.worked)} worked.`) : t(`${hours(month.worked)} gearbeitet, ${hours(month.due)} vereinbart.`, `${hours(month.worked)} worked, ${hours(month.due)} agreed.`)}{even && moves.length ? (even === 1 ? t(" Ein Tag war genau wie vereinbart.", " One day was just as agreed.") : t(` ${even} Tage waren genau wie vereinbart.`, ` ${even} days were just as agreed.`)) : ""}{month.sent ? t(" Der Monat ist beim Lohnbüro.", " The payroll office has the month.") : ""}</p>
            {#if month.open && open}<p class="says small"><Icon name="info" size={14} /> {month.open === 1 ? t("Ein Tag ist noch offen und zählt noch nicht.", "One day is still open and does not count yet.") : t(`${month.open} Tage sind noch offen und zählen noch nicht.`, `${month.open} days are still open and do not count yet.`)} <a class="lk" href="/time?{new URLSearchParams({ ...(mine ? {} : { person: person! }), week: monday(open.day) })}">{t("Ansehen", "Have a look")}</a></p>{/if}
            <ul>
              {#each month.entries as e (e.id)}
                <li class="by"><Icon name={e.kind === "paid" ? "card" : "write"} size={15} /><span><b>{e.kind === "paid" ? t("Ausgezahlt", "Paid out") : t("Richtiggestellt", "Put right")}{e.by ? t(` von ${first(e.by)}`, ` by ${first(e.by)}`) : ""}</b><small>{e.kind === "paid" ? t(`Mit dem Lohn für ${monthName(e.day)}`, `With the pay for ${monthName(e.day)}`) : e.why}</small></span><b class="n">{account(e.minutes)}</b></li>
              {/each}
              {#each moves as d (d.day)}
                <li><button onclick={() => (day = d)}>
                  <span class="d">{dayName(d.day, "short")} {+d.day.slice(8)}.</span>
                  <span class="line"><i class:minus={d.moves < 0} style:width="{(Math.abs(d.moves) / most) * 50}%"></i></span>
                  <small>{d.away && !d.work.length ? kind(d.away) : d.due ? t(`${hours(d.minutes)} statt ${hours(d.due)}`, `${hours(d.minutes)}, not ${hours(d.due)}`) : t(`${hours(d.minutes)} am freien Tag`, `${hours(d.minutes)} on a day off`)}</small>
                  <b class="n">{account(d.moves)}</b>
                </button></li>
              {/each}
            </ul>
          </section>
        {/if}
      </div>
    {/if}
  </Sheet>
{/if}

<style>
  .tall {
    height: 360px;
  }
  .big {
    margin-bottom: 6px;
  }
  .strip {
    display: flex;
    gap: 4px;
    margin: 0 -8px;
    padding: 4px 8px 8px;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .m {
    display: grid;
    flex: 1 0 3.625rem;
    justify-items: center;
    gap: 2px;
    max-width: 110px;
    padding: 10px 2px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font-variant-numeric: tabular-nums;
    transition: background var(--d1) var(--ease);
  }
  button.m:hover {
    background: var(--tint-ink);
  }
  .m.on {
    background: var(--field);
  }
  .m b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  /* The zero line lies where the highest month and the lowest both fit. */
  .pic {
    --unit: calc(112px / (var(--up) + var(--down)));
    position: relative;
    width: 100%;
    height: 112px;
    margin-bottom: 6px;
  }
  .pic::before {
    content: "";
    position: absolute;
    inset: calc(var(--up) * var(--unit)) -4px auto;
    border-top: 1px solid color-mix(in oklch, var(--ink) 16%, transparent);
  }
  .pic i {
    position: absolute;
    left: 50%;
    bottom: calc(var(--down) * var(--unit));
    width: min(28px, 60%);
    height: max(3px, calc(var(--n) * var(--unit)));
    border-radius: 6px 6px 2px 2px;
    background: linear-gradient(0deg in oklch, var(--g1, var(--viz)), var(--g2, var(--viz)));
    translate: -50% 0;
    transform-origin: bottom;
    animation: grow 0.5s var(--ease) both;
    animation-delay: calc(var(--i) * 40ms);
  }
  .pic i.minus {
    top: calc(var(--up) * var(--unit));
    bottom: auto;
    border-radius: 2px 2px 6px 6px;
    background: var(--mute);
    transform-origin: top;
  }
  .before b {
    color: var(--t2);
  }
  @keyframes grow {
    from {
      transform: scaleY(0);
    }
  }
  h3 {
    display: flex;
    justify-content: space-between;
    font-size: var(--t-lead);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .month {
    display: grid;
    gap: 8px;
  }
  .month :global(p svg) {
    display: inline;
    vertical-align: -2px;
  }
  ul {
    display: grid;
    margin: 0 -10px;
  }
  li button,
  .by {
    display: grid;
    grid-template-columns: 3.5rem minmax(3.75rem, 1fr) auto 4.75rem;
    gap: 12px;
    align-items: center;
    width: 100%;
    min-height: 44px;
    padding: 6px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    text-align: left;
    font-variant-numeric: tabular-nums;
  }
  li button:hover {
    background: var(--tint-ink);
  }
  .by {
    grid-template-columns: 20px 1fr 4.75rem;
    background: var(--field);
    margin-bottom: 4px;
  }
  .by b {
    font-weight: 500;
  }
  .by small {
    display: block;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
  }
  .m small {
    font-size: var(--t-cap);
  }
  .n {
    text-align: right;
    font-weight: 600;
  }
  .line {
    position: relative;
    height: 8px;
  }
  .line::before {
    content: "";
    position: absolute;
    inset: -4px auto -4px 50%;
    border-left: 1px solid color-mix(in oklch, var(--ink) 16%, transparent);
  }
  .line i {
    position: absolute;
    left: 50%;
    height: 100%;
    min-width: 3px;
    border-radius: 2px 9px 9px 2px;
    background: var(--light);
  }
  .line i.minus {
    right: 50%;
    left: auto;
    border-radius: 9px 2px 2px 9px;
    background: var(--mute);
  }
  @media (max-width: 45em) {
    li button {
      grid-template-columns: 3.25rem 1fr 4.375rem;
      gap: 2px 10px;
    }
    .line {
      display: none;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pic i {
      animation: none;
    }
  }
  .then {
    min-height: 3em;
  }
</style>
