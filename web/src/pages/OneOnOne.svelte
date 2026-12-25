<script lang="ts">
  // One talk between two people. Before it: what both know, and three
  // questions to think about. After it: what they agreed on, in their words,
  // and the other one's yes.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, daysTo, Doing, first, go, t, tell, titled, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import { api, type Point } from "../api.ts";
  import Points from "../parts/Points.svelte";
  import Speak from "../parts/Speak.svelte";
  import { dayName, iso, longDay, part, quoted } from "../words.ts";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const one = data(() => api.getOneOnOne({ id }), ["talks"]);
  const x = $derived(one.value);
  const mine = $derived(x?.person === me.more.id);
  const other = $derived(first((mine ? x?.leadName : x?.name) ?? ""));
  const person = $derived(first(x?.name ?? "")), lead = $derived(first(x?.leadName ?? ""));
  const left = $derived(x?.day ? daysTo(x.day) : 1);
  const doing = new Doing();

  const at = (d: string) => `${dayName(d)}, ${longDay(d)}`;
  titled(() => x && t(`Gespräch mit ${other}`, `Talk with ${other}`));
  const head = $derived.by(() => {
    if (!x) return ["", ""];
    if (x.state === "asked") return x.turn ? [t(`${other} möchte mit dir sprechen`, `${other} would like to talk with you`), t("Ein Grund steht nicht dabei, und das ist in Ordnung so. Außer dir weiß niemand davon.", "There is no reason with it, and that is fine. Nobody but you knows about it.")] : [t(`${other} sucht einen Tag`, `${other} is looking for a day`), t("Du hörst von mir, sobald er steht.", "You hear from me as soon as there is one.")];
    if (x.state === "said") return x.turn ? [t("Passt das so?", "Is this right?"), t(`${other} hat aufgeschrieben, was ihr vereinbart habt. Es gilt erst, wenn du Ja sagst.`, `${other} wrote down what you agreed on. It only counts once you say yes.`)] : [t(`Jetzt ist ${other} dran`, `Now it is ${other}'s turn`), t(`Es gilt, sobald ${other} Ja sagt oder etwas ergänzt.`, `It counts as soon as ${other} says yes or adds something.`)];
    if (x.state === "done") return [t("Das habt ihr vereinbart", "This is what you agreed on"), t(`Euer Gespräch am ${longDay(x.day!)}.`, `Your talk on ${longDay(x.day!)}.`)];
    const free = x.yearly ? t("Es gibt keine Noten und keinen Bogen.", "There are no grades and there is no form.") : "";
    if (left === 0) return [t(`Heute sprichst du mit ${other}`, `Today you talk with ${other}`), free];
    return left > 0 ? [at(x.day!), t(`Zeit für dich und ${other}. ${free}`, `Time for you and ${other}. ${free}`)] : [t(`Wie war es mit ${other}?`, `How was it with ${other}?`), t(`Gesprochen habt ihr am ${longDay(x.day!)}.`, `You talked on ${longDay(x.day!)}.`)];
  });

  // Another day.
  let moving = $state(false), day = $state("");
  const move = () => doing.do(async () => (await api.moveOneOnOne({ id, day }), (moving = false), tell(t(`Der Tag steht. ${other} bekommt eine Mail.`, `The day is set. ${other} gets a mail.`)), one.again()), true);
  const drop = () => doing.do(async () => (await api.dropOneOnOne({ id }), tell(t(`Abgesagt. ${other} weiß Bescheid.`, `Called off. ${other} knows.`)), go(mine ? "/me" : `/people/${x!.person}`)));

  // Three questions, kept while one writes. They are put into the fields once,
  // so what comes back does not get under anybody's fingers.
  const asks = [
    ["well", t("Was läuft gut?", "What goes well?")],
    ["change", t("Was soll anders werden?", "What should change?")],
    ["next", t("Was möchtest du lernen oder als Nächstes machen?", "What would you like to learn or do next?")],
  ] as const;
  /** Who asked for a talk by themselves gets one question, and the other one none. */
  const mineToAsk = $derived(x?.yearly ? asks : mine ? asks.filter(([k]) => k === "change") : []);
  let mind = $state<{ well: string; change: string; next: string; shared: boolean }>(), kept = $state(""), later: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    if (x && !mind) mind = { well: x.mine?.well ?? "", change: x.mine?.change ?? "", next: x.mine?.next ?? "", shared: !!x.mine?.shared };
  });
  async function keep() {
    clearTimeout(later);
    later = undefined;
    try {
      await api.keepThoughts({ id, ...mind! });
      kept = t("Gemerkt", "Kept");
    } catch (e) {
      kept = "";
      await doing.do(() => Promise.reject(e), true);
    }
  }
  const typed = () => ((kept = ""), clearTimeout(later), (later = setTimeout(keep, 900)));
  $effect(() => () => void (later && keep()));

  // What was agreed on.
  let words = $state(""), points = $state<Point[]>(), rest = $state<string[]>([]), over = $state(false);
  /** There is still something to think about before. */
  const ahead = $derived(left >= 0 && !over && !points);
  const telling = $derived(!!x && ((x.state === "set" && (left <= 0 || over)) || (x.state === "done" && !x.points.length && over)));
  const sort = () =>
    doing.do(async () => {
      const out = await api.sortAgreements({ id, words });
      points = [...(points ?? []), ...out.points];
      rest = out.rest;
      if (!points.length) points = [{ words: words.trim(), who: "person" }];
      words = "";
    }, true);
  const send = (l: Point[]) =>
    doing.do(async () => {
      const y = await api.keepAgreements({ id, points: l.map((p) => ({ words: p.words, who: p.who, day: p.day || undefined })) });
      points = undefined;
      over = false;
      tell(y.state === "done" ? t("Eingetragen. Schön, dass ihr geredet habt.", "Entered. Good that you talked.") : t(`${other} liest es jetzt.`, `${other} reads it now.`));
      one.again();
    }, true);
  const yes = () => doing.do(async () => (await api.confirmAgreements({ id }), tell(t("Gilt. Was einen Tag hat, bringe ich rechtzeitig wieder.", "It counts. What has a day I bring back in time.")), one.again()), true);
  const who = (p: Point) => (p.who === "company" ? t("die Firma", "the company") : p.who === "person" ? person : lead);
  const icons = { hours: "clock", pay: "card", account: "clock", leave: "sun", proof: "shield", wish: "chat", course: "bk", agreed: "check" } as const;
  const last = $derived(x?.facts?.filter((f) => f.kind === "agreed") ?? []), facts = $derived(x?.facts?.filter((f) => f.kind !== "agreed") ?? []);
  const reads = $derived(mind?.shared ? t(`${other} kann es vor dem Gespräch lesen.`, `${other} can read it before the talk.`) : t("Das liest nur du. In einem Jahr lösche ich es.", "Only you read this. I delete it in a year."));
</script>

<div class="page">
  {#if one.fault}<Lost fault={one.fault} again={one.again} to="/me" all={t("Zu meiner Akte", "To my file")} />
  {:else if !x || !mind}<div class="wait top"></div><div class="wait tall"></div>
  {:else}
    <header class="head me">
      <Avatar name={(mine ? x.leadName : x.name)} size={76} />
      <div class="mid">
        <p class="eyebrow"><a class="lk" href={mine ? "/me" : `/people/${x.person}`}>{x.yearly ? t(`Das jährliche Gespräch, ${person} und ${lead}`, `The yearly talk, ${person} and ${lead}`) : t(`Ein Gespräch, ${person} und ${lead}`, `A talk, ${person} and ${lead}`)}</a></p>
        <h1 class="headline">{head[0]}</h1>
        <p class="lead">{head[1]}</p>
      </div>
      {#if x.state === "set" || (x.state === "asked" && !x.turn)}
        <div class="acts">
          <Menu label={t("Mehr", "More")} class="b l round" items={[
            ...(x.state === "set" ? [{ label: t("Anderer Tag", "Another day"), press: () => ((moving = true), (day = x!.day! > iso(new Date()) ? x!.day! : "")) }] : []),
            ...(x.state === "set" && left > 0 && !over ? [{ label: t("Wir haben schon gesprochen", "We have talked already"), press: () => (over = true) }] : []),
            { label: x.state === "set" ? t("Absagen", "Call it off") : t("Doch nicht nötig", "Not needed after all"), hint: t(`${other} bekommt Bescheid`, `${other} is told`), press: () => void drop() },
          ]}><Icon name="dots" size={16} /></Menu>
        </div>
      {/if}
    </header>

    {#if moving}
      <form class="card need when" onsubmit={(e) => (e.preventDefault(), move())}>
        <!-- svelte-ignore a11y_autofocus -->
        <label class="field"><span>{t("An welchem Tag?", "On which day?")}</span><input type="date" bind:value={day} min={iso(new Date())} required autofocus /></label>
        <div class="acts"><button class="b p l" disabled={doing.now}>{t(`${other} den Tag vorschlagen`, `Propose the day to ${other}`)}</button><button type="button" class="b q l" onclick={() => (moving = false)}>{t("Zurück", "Back")}</button></div>
      </form>
    {:else if x.state === "asked" && x.turn}
      <section class="card need">
        <p class="t-title">{x.suggest ? at(x.suggest) : t("Wähl bald einen ruhigen Tag", "Pick a quiet day soon")}</p>
        <p class="says">{x.suggest ? t("Da seid ihr beide da. Eine halbe Stunde in Ruhe genügt meist.", "You are both here on that day. Half an hour in peace is mostly enough.") : t("Eine halbe Stunde in Ruhe genügt meist.", "Half an hour in peace is mostly enough.")}</p>
        <div class="acts gap">
          {#if x.suggest}<button class="b p l" disabled={doing.now} onclick={() => ((day = x!.suggest!), void move())}>{t("Tag vorschlagen", "Propose the day")}</button>{/if}
          <button class="b l" onclick={() => ((moving = true), (day = ""))}>{t("Anderer Tag", "Another day")}</button>
        </div>
      </section>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}

    {#if (telling && (left || over)) || points}{@render tellIt()}
    {:else if x.state === "said" || x.state === "done"}
      <section class="card" class:need={x.state === "said" && x.turn}>
        {#if x.points.length}<Points points={x.points} {who} tick={x.state === "done"} ondone={one.again} />
        {:else}<p class="says">{t("Nichts Festes. Das ist auch gut, geredet habt ihr trotzdem.", "Nothing firm. That is fine too, you have talked all the same.")}</p>{/if}
        {#if x.state === "said"}
          <div class="acts gap">
            {#if x.turn}<button class="b p l" disabled={doing.now} onclick={yes}>{t("Passt so", "Fine like this")}</button>{/if}
            <button class="b l" onclick={() => (points = x!.points.map((p) => ({ ...p })))}>{x.turn ? t("Etwas ändern oder ergänzen", "Change or add something") : t("Noch einmal ändern", "Change it once more")}</button>
          </div>
        {:else if !x.points.length}<div class="acts gap"><button class="b l" onclick={() => (over = true)}>{t("Doch etwas aufschreiben", "Write something down after all")}</button></div>{/if}
      </section>
    {/if}

    {#if x.state === "set" || x.state === "asked"}
      <div class={ahead && (facts.length || last.length || x.theirs) ? "cols" : "stack"}>
        {#if ahead && mineToAsk.length}<section class="card">
          <h2 class="ct"><Icon name="write" />{x.yearly ? t("Drei Fragen zum Nachdenken", "Three questions to think about") : t("Wenn du magst, schreib es schon auf", "If you like, write it down already")}<span class="end" aria-live="polite">{kept}</span></h2>
          <div class="stack asks">
            {#each mineToAsk as [k, q] (k)}<label class="field"><span>{!mine && k === "next" ? t(`Was könnte ${person} lernen oder als Nächstes machen?`, `What could ${person} learn or do next?`) : q}</span><textarea rows="2" bind:value={mind[k]} oninput={typed}></textarea></label>{/each}
          </div>
          <div class="sw-row"><div><b>{t(`${other} darf es vorher lesen`, `${other} may read it before`)}</b><small>{reads}</small></div><button class="sw" role="switch" aria-checked={mind.shared} aria-label={t(`${other} darf es vorher lesen`, `${other} may read it before`)} onclick={() => ((mind!.shared = !mind!.shared), void keep())}></button></div>
        </section>{/if}
        {#if facts.length || last.length || x.theirs}
          <div class="stack">
            {#if x.theirs}
              <section class="card">
                <h2 class="ct"><Icon name="chat" />{t(`Das gibt dir ${other} vorher mit`, `What ${other} lets you read before`)}</h2>
                <dl class="said">{#each asks as [k, q] (k)}{#if x.theirs[k]}<dt>{k !== "next" ? q : mine ? t("Was könntest du lernen oder als Nächstes machen?", "What could you learn or do next?") : t(`Was möchte ${person} lernen oder als Nächstes machen?`, `What would ${person} like to learn or do next?`)}</dt><dd>{x.theirs[k]}</dd>{/if}{/each}</dl>
              </section>
            {/if}
            {#if last.length}
              <section class="card">
                <h2 class="ct"><Icon name="todo" />{t("Vom letzten Mal", "From last time")}</h2>
                <Points points={last.map((f) => ({ words: f.big, who: f.text, day: f.day, done: f.done }))} who={(p) => p.who} tick={false} />
              </section>
            {/if}
            {#if facts.length}
              <section class="card">
                <h2 class="ct"><Icon name="info" />{t("Das wisst ihr beide", "What you both know")}</h2>
                <ul class="facts">{#each facts as f, i (i)}<li><Icon name={icons[f.kind as keyof typeof icons] ?? "info"} size={16} /><span><b class:num={/^[\d.,:−+ ]/.test(f.big)}>{f.big}</b><small>{f.text}</small></span></li>{/each}</ul>
                <p class="mute small gap">{t("Von mir zusammengetragen und für euch beide gleich. Kein Urteil, kein Vergleich.", "Put together by me and the same for both of you. No judgement, no comparison.")}</p>
              </section>
            {/if}
          </div>
        {/if}
      </div>
    {/if}
    {#if telling && !left && !over && !points}{@render tellIt()}{/if}
    <p class="mute small foot">{x.says}</p>
  {/if}
</div>

{#snippet tellIt()}
  <section class="card need">
    <h2 class="ct"><Icon name="write" />{t("Was habt ihr vereinbart?", "What did you agree on?")}</h2>
    {#if points}
      <ul class="edit">
        {#each points as p, i (i)}
          <li>
            <label class="field"><span class="vh">{t(`Punkt ${i + 1}`, `Point ${i + 1}`)}</span><textarea rows="1" bind:value={p.words}></textarea></label>
            <div class="who">
              <div class="seg" role="radiogroup" aria-label={t("Wer macht es?", "Who does it?")}>{#each [["person", person], ["lead", lead], ["company", t("Firma", "Company")]] as [k, n] (k)}<button type="button" role="radio" aria-checked={p.who === k} onclick={() => (p.who = k!)}>{n}</button>{/each}</div>
              <label class="by"><span>{t("bis", "by")}</span><input class="in" type="date" value={p.day ?? ""} onchange={(e) => (p.day = e.currentTarget.value)} aria-label={t("Bis wann, wenn ihr einen Tag habt", "By when, if you have a day")} /></label>
              <button type="button" class="b q round" aria-label={t("Punkt weg", "Take the point out")} title={t("Punkt weg", "Take the point out")} onclick={() => (points = points!.filter((_, j) => j !== i))}><Icon name="x" size={14} /></button>
            </div>
          </li>
        {/each}
      </ul>
      {#if rest.length}<p class="mute small gap">{t("Nicht dabei, weil darin niemand etwas vorhat: ", "Left out, because nobody plans anything in it: ")}{rest.map(quoted).join(" ")}</p>{/if}
      {#if points.some((p) => p.who === "company")}<p class="says small gap">{t("Was die Firma tun soll, liest auch, wer sich um Personal kümmert. Alles andere bleibt bei euch.", "What the company is to do, who looks after people reads too. Everything else stays with you.")}</p>{/if}
      <div class="acts gap">
        <button class="b p l" disabled={doing.now || !points.length || points.some((p) => !p.words.trim())} onclick={() => send(points!)}>{t(`${other} zu lesen geben`, `Give it to ${other} to read`)}</button>
        <button class="b l" disabled={points.length >= 12} onclick={() => (points = [...points!, { words: "", who: "person" }])}>{t("Noch ein Punkt", "One more point")}</button>
        <button class="b q l" onclick={() => ((points = undefined), (rest = []))}>{t("Zurück", "Back")}</button>
      </div>
    {:else}
      <p class="says">{t(`Erzähl es in zwei, drei Sätzen, so wie ihr es gesagt habt. Ich mache Punkte daraus, und ${other} liest sie.`, `Tell it in two or three sentences, the way you said it. I make points of it, and ${other} reads them.`)}</p>
      <label class="field gap"><span class="vh">{t("Was ihr vereinbart habt", "What you agreed on")}</span><textarea bind:value={words} placeholder={t(`${person} zeigt den Neuen bis Ende März die Brezeln. Ich frage nach dem Kurs.`, `${person} shows the new ones the pretzels by the end of March. I ask about the course.`)}></textarea></label>
      <div class="acts gap">
        <button class="b p l" disabled={!words.trim() || doing.now} onclick={sort}>{doing.now ? t("Ich sortiere", "Sorting it") : t("Punkte daraus machen", "Make points of it")}</button>
        <Speak {me} onsaid={(s) => (words = [words.trim(), s].filter(Boolean).join(" "))} />
        <button class="b l" disabled={doing.now} onclick={() => send([])}>{t("Nichts Festes vereinbart", "Nothing firm agreed")}</button>
      </div>
    {/if}
  </section>
{/snippet}

<style>
  .top {
    height: 140px;
  }
  .tall {
    height: 320px;
  }
  .me {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 20px 28px;
  }
  .me .mid {
    display: grid;
    flex: 1 1 20rem;
    gap: 6px;
  }
  @media (max-width: 45em) {
    .me {
      justify-content: space-between;
    }
    .me .mid {
      order: 1;
      flex-basis: 100%;
    }
  }
  .when {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 14px 20px;
  }
  .when .field {
    flex: 0 1 15rem;
  }
  .gap {
    margin-top: 16px;
  }
  .asks {
    gap: 18px;
  }
  .asks textarea {
    min-height: 68px;
  }
  .sw-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 20px;
    margin-top: 20px;
  }
  .sw-row > div {
    display: grid;
    gap: 2px;
  }
  .sw-row b {
    font-weight: 500;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 11.875rem), 1fr));
    gap: 18px 20px;
  }
  .facts li {
    display: flex;
    gap: 12px;
  }
  .facts li > :global(svg) {
    margin-top: 4px;
    color: var(--t2);
  }
  .facts span {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .facts b {
    font-weight: 600;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .facts .num {
    font-size: var(--t-title);
    font-variant-numeric: tabular-nums;
    line-height: 1.2;
  }
  .said {
    display: grid;
    gap: 6px;
  }
  .said dt {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .said dd {
    margin-bottom: 12px;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .edit {
    display: grid;
    gap: 20px;
  }
  .edit li {
    display: grid;
    gap: 10px;
  }
  .edit textarea {
    min-height: 44px;
    resize: none;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
  }
  .by {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .by .in {
    width: 10rem;
  }
  .who .round {
    margin-left: auto;
  }
  @media (max-width: 45em) {
    .by {
      order: 1;
      flex-basis: 100%;
    }
  }
  .foot {
    padding: 8px 0;
  }
</style>
