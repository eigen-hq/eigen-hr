<script lang="ts">
  // Once a year: what everyone has, what it would be with a raise, and one
  // yes. The bars are money and nothing else: how someone works is not here.
  import { data, day, Doing, first, list, money, num, t, tell, titled } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type PayRound } from "../api.ts";
  import { cents, decimal, typed } from "../parts/number.ts";
  import { longDay, monthName } from "../words.ts";
  type Row = PayRound["people"][number];

  let by = $state<"percent" | "cents">("percent"), much = $state(""), since = $state(""), note = $state(""), redo = $state(false);
  let own = $state<Record<string, number>>({});
  // What is asked, a moment after the last key.
  let ask = $state.raw<Parameters<typeof api.getPayRound>[0]>({});
  const built = () => ({ since: since || undefined, percent: by === "percent" ? decimal(much) : undefined, cents: by === "cents" ? cents(much) : undefined, own: Object.entries(own).map(([person, pay]) => ({ person, pay })) });
  let due: ReturnType<typeof setTimeout> | undefined;
  const count = () => (clearTimeout(due), (due = setTimeout(() => (ask = built()), 250)));
  const round = data(() => api.getPayRound(ask), ["terms", "papers", "people", "settings"]);
  const r = $derived(round.value);
  titled(() => t("Gehaltsrunde", "Pay round"));
  // The last round is the place to start from.
  let begun = false;
  $effect(() => {
    if (!r || begun) return;
    begun = true;
    since = r.since;
    if (r.last && !r.drafts && !r.people.some((x) => x.why === "told")) (much = num(Math.round(r.last.percent * 2) / 2)), count();
  });

  const whole = (c: number) => money(Math.round(c / 100) * 100);
  const month = (x: Row, pay: number) => (x.per === "hour" ? (pay * x.weekly * 52) / 720 : pay);
  const top = $derived(Math.max(1, ...(r?.people ?? []).map((x) => month(x, x.new))));
  const more = $derived((r?.people ?? []).filter((x) => x.new > x.pay && !["told", "later"].includes(x.why ?? "")));
  const told = $derived((r?.people ?? []).filter((x) => x.why === "told"));
  const written = $derived(!!r?.drafts && !redo), over = $derived(!r?.drafts && !redo && told.length > 0);
  const plus = $derived((r?.new ?? 0) - (r?.now ?? 0));
  const year = (d: string) => monthName(d) + " " + d.slice(0, 4);
  const long = $derived((r?.people ?? []).filter((x) => x.pay && r!.since > `${+x.from.slice(0, 4) + 2}${x.from.slice(4)}` && !["trainee", "later", "told"].includes(x.why ?? "")));
  const starts = $derived.by(() => {
    const d = new Date(), l = new Set(r ? [r.since] : []);
    for (let i = 1; i < 7; i++) l.add(new Date(Date.UTC(d.getFullYear(), d.getMonth() + i, 1)).toISOString().slice(0, 10));
    return [...l].sort();
  });
  const share = (x: Row) => (x.new > x.pay ? `+${money(x.new - x.pay)}, ${num(Math.round(((x.new - x.pay) / x.pay) * 1000) / 10)} %` : t("bleibt", "stays"));
  const says = (x: Row) =>
    x.why === "told" ? t("hat den Brief", "has the letter") : x.why === "later" ? t(`ab ${longDay(x.later!)} schon anders vereinbart`, `agreed otherwise from ${longDay(x.later!)}`) : x.why === "unknown" ? t("noch kein Gehalt eingetragen", "no pay entered yet") : x.why === "trainee" ? t("Ausbildung und Praktikum haben eigene Sätze", "apprentices and interns have pay of their own") : x.why === "wage" ? t("auf den Mindestlohn", "to the minimum wage") : t(`seit ${year(x.from)}`, `since ${year(x.from)}`);
  const open = (x: Row) => !written && !over && !["told", "later", "unknown"].includes(x.why ?? "");

  /** A single one typed: today's pay is no raise, an empty field is like everyone. */
  function set(x: Row, v: string) {
    const c = cents(v);
    if (c === undefined) delete own[x.person];
    else own[x.person] = c;
    ask = built();
  }
  const doing = new Doing();
  const raise = () =>
    doing.do(async () => {
      const out = await api.raisePay({ ...built(), note: note.trim() || undefined });
      redo = false;
      tell(out.drafts === 1 ? t("Ein Gehalt ist angehoben.", "The pay of one person is raised.") : t(`${out.drafts} Gehälter sind angehoben.`, `The pay of ${out.drafts} people is raised.`), { undo: true });
      ask = { since: out.since };
      own = {};
      scrollTo({ top: 0, behavior: "smooth" });
    }, true);
  let print = $state.raw<string[]>([]);
  const hand = () => doing.do(async () => ((print = (await api.handOutRaises({})).print ?? []), tell(t("Alle haben ihren Brief.", "Everyone has their letter.")), round.again()), true);
</script>

<div class="page">
  {#if !r}{#if round.fault}<Fault fault={round.fault} again={round.again} />{:else}<div class="wait tall"></div>{/if}
  {:else}
    <header class="head headrow">
      <div>
        <p class="eyebrow"><a class="lk" href="/payroll">{t("Lohn", "Payroll")}</a>, {t("Gehaltsrunde", "Pay round")}</p>
        <h1 class="headline">{over ? t("Alle haben ihren Brief.", "Everyone has their letter.") : written ? t("Die Briefe liegen bereit.", "The letters are ready.") : t("Wie viel mehr bekommen alle?", "How much more does everyone get?")}</h1>
        <p class="lead">
          {#if over}{t(`Das neue Gehalt gilt ab ${longDay(r.since)}. Das Lohnbüro erfährt es mit dem Monat.`, `The new pay holds from ${longDay(r.since)}. The payroll office hears of it with the month.`)}
          {:else if written}{t(`Das neue Gehalt gilt ab ${longDay(r.since)}. Bis du die Briefe austeilst, weiß niemand davon. Willst du es selbst erzählen, tu das zuerst.`, `The new pay holds from ${longDay(r.since)}. Nobody knows until you hand out the letters. If you want to tell them yourself, do that first.`)}
          {:else}{t(`Heute sind es zusammen ${whole(r.now)} im Monat.`, `Today it is ${whole(r.now)} a month altogether.`)}{r.last ? t(` Die letzte Runde war im ${year(r.last.since)}, im Schnitt ${num(r.last.percent)} Prozent.`, ` The last round was in ${year(r.last.since)}, ${num(r.last.percent)} percent on average.`) : ""}{/if}
        </p>
      </div>
      {#if written}<div class="acts"><button class="b p l" disabled={doing.now} onclick={hand}>{r.drafts === 1 ? t("Austeilen", "Hand it out") : t(`Alle ${r.drafts} austeilen`, `Hand out all ${r.drafts}`)}</button><button class="b l" onclick={() => (redo = true)}>{t("Zahlen ändern", "Change the numbers")}</button></div>{/if}
    </header>

    {#if doing.fault}<section class="card"><Fault fault={doing.fault} small /></section>{/if}
    {#if print.length}<section class="card need"><p class="t-title">{t(`Ausdrucken für ${list(print)}`, `Print for ${list(print)}`)}</p><p class="says">{t("Ohne Konto kommt der Brief auf Papier. Öffne ihn unten mit einem Klick.", "Without an account the letter comes on paper. Open it below with a click.")}</p></section>{/if}

    <section class="card top">
      {#if !written && !over}
        <div class="much">
          <div class="seg" role="radiogroup" aria-label={t("Wie?", "How?")}><button role="radio" aria-checked={by === "percent"} onclick={() => by !== "percent" && ((by = "percent"), (much = ""), count())}>{t("Prozent", "Percent")}</button><button role="radio" aria-checked={by === "cents"} onclick={() => by !== "cents" && ((by = "cents"), (much = ""), count())}>{t("Euro im Monat", "Euros a month")}</button></div>
          <div class="line"><label class="big"><input inputmode="decimal" bind:value={much} oninput={count} aria-label={by === "percent" ? t("Prozent mehr für alle", "Percent more for everyone") : t("Euro mehr für alle", "Euros more for everyone")} placeholder="0" size="4" /><span aria-hidden="true">{by === "percent" ? "%" : "€"}</span></label>
          <label class="from"><span>{t("ab", "from")}</span><select class="in" bind:value={since} onchange={() => (ask = built())}>{#each starts as s (s)}<option value={s}>{year(s)}</option>{/each}</select></label></div>
          {#if by === "cents"}<p class="says small">{t("Wer Teilzeit arbeitet, bekommt seinen Anteil.", "Part time gets its share.")}</p>{/if}
        </div>
      {/if}
      <div class="sum" aria-live="polite">
        <p class="t-num">+{whole(plus)}</p>
        <p class="says">{t(`mehr im Monat, ${whole(plus * 12)} im Jahr. Dazu kommen die Beiträge der Firma, etwa ein Fünftel davon.`, `more a month, ${whole(plus * 12)} a year. What the company pays into social security comes on top, about a fifth of it.`)}</p>
        <div class="track"><i style:width="{(r.now / Math.max(r.new, 1)) * 100}%"></i><i class="new"></i></div>
      </div>
    </section>
    {#if round.fault}<section class="card"><Fault fault={round.fault} small /></section>{/if}

    <section class="card">
      {#if long.length && !written && !over}<p class="says long">{long.length === 1 ? t(`${long[0]!.name} hat seit über zwei Jahren dasselbe Gehalt.`, `${long[0]!.name} has had the same pay for more than two years.`) : t(`${list(long.map((x) => x.name))} haben seit über zwei Jahren dasselbe Gehalt.`, `${list(long.map((x) => x.name))} have had the same pay for more than two years.`)}</p>{/if}
      <ul>
        {#each r.people as x (x.person)}
          <li>
            <Avatar name={x.name} size={32} />
            <div class="who"><a href="/people/{x.person}"><b>{x.name}</b></a><small>{#if x.paper && (written || over)}<a class="lk" href="/papers/{x.paper}">{x.why === "told" ? says(x) : t("Brief lesen", "Read the letter")}<span class="vh">, {x.name}</span></a>{:else}{says(x)}{/if}</small></div>
            <div class="track" aria-hidden="true"><i style:width="{(month(x, x.pay) / top) * 100}%"></i>{#if x.new > x.pay}<i class="new" style:width="{(month(x, x.new - x.pay) / top) * 100}%"></i>{/if}</div>
            <div class="pay">
              {#if open(x)}<label><input class="in" inputmode="decimal" value={typed(x.new)} aria-label={t(`Neues Gehalt für ${x.name}`, `New pay for ${x.name}`)} onchange={(e) => set(x, e.currentTarget.value)} /><span aria-hidden="true">{x.per === "hour" ? "€/h" : "€"}</span></label>
              {:else}<b>{x.new ? money(x.new) : ""}{x.per === "hour" ? "/h" : ""}</b>{/if}
              <small>{share(x)}{#if own[x.person] !== undefined && open(x)}, <button class="lk" onclick={() => set(x, "")}>{t("wie alle", "like everyone")}</button>{/if}</small>
            </div>
          </li>
        {/each}
      </ul>
    </section>

    {#if !written && !over}
      <section class="card last">
        <label class="field"><span>{t("Ein Satz von euch für jeden Brief, wenn ihr mögt", "A sentence from you for every letter, if you like")}</span><textarea class="in" rows="2" bind:value={note} placeholder={t("Danke für ein gutes Jahr.", "Thank you for a good year.")}></textarea></label>
        <div class="acts"><button class="b p l" disabled={doing.now || !more.length} onclick={raise}>{more.length === 1 ? t(`Gehalt von ${first(more[0]!.name)} anheben`, `Raise the pay of ${first(more[0]!.name)}`) : t(`${more.length} Gehälter anheben`, `Raise the pay of ${more.length} people`)}</button>{#if redo}<button class="b q l" onclick={() => ((redo = false), (own = {}), (ask = { since: r!.since }))}>{t("Abbrechen", "Cancel")}</button>{/if}</div>
        <p class="says small">{t(`Danach steht das neue Gehalt ab ${longDay(r.since)} in den Akten, und für alle liegt ein Brief bereit. Austeilen kannst du ihn, wann du willst.`, `After that the new pay stands in the files from ${longDay(r.since)}, and a letter is ready for everyone. You hand them out when you like.`)}</p>
      </section>
    {/if}
  {/if}
</div>

<style>
  .tall {
    height: 620px;
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 28px 56px;
  }
  .much {
    display: grid;
    justify-items: start;
    gap: 14px;
    flex: 1 1 20rem;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px 18px;
  }
  .big {
    display: flex;
    align-items: baseline;
    gap: 6px;
    padding: 2px 18px;
    border-radius: var(--r-md);
    background: var(--field);
    box-shadow: inset 0 0 0 1px var(--edge);
    font-size: 2.5rem;
    font-weight: 600;
    letter-spacing: var(--tr-d);
  }
  .big:focus-within {
    outline: 2px solid var(--ink);
  }
  .big input {
    width: 3.2ch;
    min-height: 60px;
    padding: 0;
    border: 0;
    outline: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: 2.5rem !important; /* larger than the kit's size for fields on a phone */
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .from {
    display: flex;
    align-items: center;
    gap: 10px;
    color: var(--t2);
  }
  .sum {
    display: grid;
    gap: 6px;
    flex: 1 1 20rem;
  }
  .sum .track {
    margin-top: 8px;
  }
  .track {
    display: flex;
    gap: 2px;
    height: 12px;
    min-width: 0;
  }
  .track i {
    border-radius: 99px;
    background: color-mix(in oklch, var(--ink) 16%, transparent);
    transition: width 0.4s var(--ease);
  }
  .track .new {
    min-width: 6px;
    background: var(--light);
    box-shadow: 0 0 14px -4px color-mix(in oklch, var(--g1) 60%, transparent);
  }
  .sum .new {
    flex: 1;
  }
  .long {
    margin-bottom: 14px;
  }
  li {
    display: grid;
    grid-template-columns: 32px minmax(9.375rem, 1fr) minmax(7.5rem, 1.6fr) 15.625rem;
    align-items: center;
    gap: 6px 14px;
    padding: 10px 0;
  }
  .who,
  .pay {
    display: grid;
    min-width: 0;
  }
  .who a {
    display: inline-flex;
    align-items: center;
    min-height: 24px;
  }
  .pay {
    grid-template-columns: 7.375rem 1fr;
    align-items: center;
    gap: 12px;
    font-variant-numeric: tabular-nums;
  }
  .pay label {
    position: relative;
  }
  .pay label span {
    position: absolute;
    right: 12px;
    top: 50%;
    translate: 0 -50%;
    color: var(--t2);
    font-size: var(--t-sm);
    pointer-events: none;
  }
  .pay input {
    padding-right: 2.6rem;
    text-align: right;
  }
  .pay > b {
    text-align: right;
    white-space: nowrap;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  small button {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
  }
  .last {
    display: grid;
    gap: 14px;
  }
  @media (max-width: 45em) {
    li {
      grid-template-columns: 32px minmax(0, 1fr) 7.375rem;
      padding: 12px 0;
    }
    li .track {
      grid-area: 2 / 1 / auto / span 2;
    }
    .pay {
      display: contents;
    }
    .pay > :first-child {
      grid-area: 1 / 3;
    }
    .pay small {
      grid-area: 2 / 3;
      text-align: right;
    }
    .pay input {
      min-height: 44px;
    }
  }
  @media (max-width: 22em) {
    li {
      grid-template-columns: 32px minmax(0, 1fr) minmax(0, 1fr);
    }
    .who {
      grid-column: 2 / -1;
    }
    .pay > :first-child {
      grid-area: 2 / 2 / auto / span 2;
    }
    li .track {
      grid-area: 3 / 1 / auto / span 2;
    }
    .pay small {
      grid-area: 3 / 3;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .track i {
      transition: none;
    }
  }
</style>
