<script lang="ts">
  // Is everything there if somebody checks? What is missing stands open with
  // the one step that helps, what is there is one line, and one press makes
  // the list to show.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, Doing, first, go, list, num, t, tell, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Topic } from "../api.ts";
  import { iso } from "../words.ts";
  import Ends from "../parts/Ends.svelte";
  import GiveSheet from "../parts/GiveSheet.svelte";
  import HeldSheet from "../parts/HeldSheet.svelte";
  import PeopleBeads from "../parts/People.svelte";
  import ProofSheet from "../parts/ProofSheet.svelte";
  import TopicSheet from "../parts/TopicSheet.svelte";
  import TradeSheet from "../parts/TradeSheet.svelte";
  import { done, stand, tables, waiting } from "../parts/proofs.ts";
  let { me }: { me: Me } = $props();
  const hr = $derived(!!me.more.hr);
  const all = data(() => api.getProofs({}), [...tables, "terms"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const v = $derived(all.value);
  const open = $derived(v?.topics.filter((x) => x.open) ?? []);
  const there = $derived(v?.topics.filter((x) => !x.open) ?? []);
  const fresh = $derived(hr && !!v && !v.watch.since && !v.topics.length && !v.things.length);
  const key = (x: Topic) => x.id + "|" + x.title;
  let picked = $state<string>(), trade = $state(false), change = $state(""), enter = $state<{ person?: string; name?: string; kind?: string; title?: string }>();
  const topic = $derived(v?.topics.find((x) => key(x) === picked));
  const holding = $derived(v?.topics.find((x) => x.id === at.query.get("hold") && x.sort === "held"));
  const giving = $derived(at.query.get("new")), adding = $derived(at.query.get("add")), listing = $derived(at.query.has("list")), asked = $derived(at.query.has("trade"));
  const back = () => go("/proofs", true);
  const doing = new Doing();
  const remind = (x: Topic) =>
    doing.do(async () => {
      const l = (await api.remindAbout({ topic: x.id })).people;
      tell(l.length ? t(`Erinnert: ${l.map(first).join(", ")}.`, `Reminded: ${l.map(first).join(", ")}.`) : t("Heute ging schon eine Mail raus. Oder sie sind gerade nicht da.", "A mail went out today already. Or they are away right now."));
    });
  /** The step that helps most with a topic, if there is one for everybody at once. */
  const step = (x: Topic): { label: string; press: () => unknown } | undefined => {
    const l = x.people.filter((m) => !done(m));
    if (l.some((m) => m.seen || m.asks)) return { label: t("Ansehen", "Have a look"), press: () => (picked = key(x)) };
    if (x.sort === "held" && l.some((m) => m.state !== "said" && !m.starts)) return { label: t("Stichpunkte", "The points"), press: () => go("/proofs?hold=" + x.id, true) };
    if (l.some((m) => m.state !== "open" && !m.noAccount) && (hr || x.sort !== "proof")) return { label: t("Erinnern", "Remind"), press: () => remind(x) };
  };
  /** Somebody has to do something: it is late, asked about, to be looked at or to be held. */
  const needs = (x: Topic) => x.people.some((m) => m.state === "late" || m.asks || (!done(m) && (m.seen || (x.sort === "held" && m.state !== "said" && !m.starts))));
  const stuck = $derived(open.filter(needs));
  const groups = $derived([
    { icon: "todo" as const, name: t("Hier hängt es", "Here it is stuck"), topics: stuck, steps: true },
    { icon: "clock" as const, name: t("Läuft von selbst", "Runs by itself"), topics: open.filter((x) => !needs(x)), steps: false },
  ].filter((g) => g.topics.length));
  const headline = $derived(!v ? " " : fresh ? t("Was braucht ihr, wenn jemand prüft?", "What do you need when someone checks?") : !v.topics.length ? t("Hier steht noch nichts.", "Nothing here yet.") : !open.length ? (v.hidden ? t("Alles da, was du siehst.", "All there that you see.") : t("Alles da.", "All there.")) : !stuck.length ? t("Alles läuft.", "All is running.") : stuck.length === 1 ? t(`Eins hängt: ${stuck[0]!.title}.`, `One is stuck: ${stuck[0]!.title}.`) : t(`Bei ${stuck.length} Themen hängt es.`, `${stuck.length} topics are stuck.`));

  // The list to show: every proof on a line. What is about health or where
  // someone is from is left out until somebody asks for exactly that.
  const exact = (d: string, month: "2-digit" | "long" = "2-digit") => new Date(d + "T12:00").toLocaleDateString(t("de-DE", "en-GB"), { day: "2-digit", month, year: "numeric" });
  let extra = $state.raw<string[]>([]);
  const shown = $derived(v?.topics.filter((x) => !x.quiet || extra.includes(key(x))) ?? []);
  const quiet = $derived(v?.topics.filter((x) => x.quiet) ?? []);
</script>

<div class="page" class:listing>
  {#if listing && v && hr}
    <header class="head headrow">
      <div>
        <p class="eyebrow">{t("Nachweise", "Proofs")}{v.company ? `, ${v.company}` : ""}</p>
        <h1 class="headline">{t(`Stand vom ${exact(iso(new Date()), "long")}`, `As of ${exact(iso(new Date()), "long")}`)}</h1>
      </div>
      <div class="acts off">
        <button class="b p l" onclick={() => print()}>{t("Drucken oder als PDF sichern", "Print, or save as PDF")}</button>
        <button class="b l" onclick={back}>{t("Zurück", "Back")}</button>
      </div>
    </header>
    {#if quiet.length}<section class="card off"><p class="says">{t("Diese Angaben sind vertraulich und stehen nur auf der Liste, wenn du sie dazunimmst:", "These are confidential and are on the list only if you add them:")}</p><div class="acts gap">{#each quiet as x (key(x))}<button class="chip" aria-pressed={extra.includes(key(x))} onclick={() => (extra = extra.includes(key(x)) ? extra.filter((y) => y !== key(x)) : [...extra, key(x)])}>{x.title}</button>{/each}</div></section>{/if}
    {#each shown as x (key(x))}
      <section class="card tb">
        <h2 class="t-title">{x.title}</h2>
        <table>
          <thead><tr><th>{t("Name", "Name")}</th><th>{x.sort === "proof" ? (x.seen ? t("Gesehen am", "Seen on") : t("Vom", "From")) : t("Bestätigt am", "Confirmed on")}</th><th>{x.sort === "proof" && !x.seen ? t("Gilt bis", "Holds until") : t("Wieder dran", "Due again")}</th><th>{t("Stand", "State")}</th></tr></thead>
          <tbody>{#each x.people.toSorted((a, b) => a.name.localeCompare(b.name)) as m (m.person)}<tr><td>{m.name}</td><td class="d">{m.on ? exact(m.on) : ""}</td><td class="d">{m.until ? exact(m.until) : x.sort === "proof" && m.state === "ok" ? t("unbegrenzt", "no end") : ""}</td><td>{done(m) ? t("in Ordnung", "in order") : m.starts ? t(`fängt am ${exact(m.starts)} an`, `starts on ${exact(m.starts)}`) : m.asks ? t("noch nicht bestätigt", "not confirmed yet") : stand(m)}</td></tr>{/each}</tbody>
        </table>
      </section>
    {/each}
  {:else}
    <header class="head headrow">
      <div>
        <p class="eyebrow">{t("Nachweise", "Proofs")}</p>
        <h1 class="headline">{headline}</h1>
        {#if v && !fresh}<p class="lead">{hr ? t("Ich frage alle rechtzeitig selbst. Was hängt, steht oben.", "I ask everyone in time by myself. What is stuck stands at the top.") : `${t("So steht es um dein Team.", "This is how your team stands.")} ${v.hidden ?? ""}`}</p>{/if}
      </div>
      {#if v && !fresh}<div class="acts">
        {#if hr}<a class="b q l" href="/accidents">{t("Unfälle", "Accidents")}</a>{/if}
        {#if hr && v.topics.length}<button class="b l" onclick={() => go("/proofs?list=1")}><Icon name="list" size={14} />{t("Liste zum Vorzeigen", "List to show")}</button>{/if}
        <button class="b l" onclick={() => go("/proofs?new=1", true)}><Icon name="plus" size={14} />{t("Etwas zum Lesen geben", "Give something to read")}</button>
      </div>{/if}
    </header>

    {#if all.fault}<Fault fault={all.fault} again={all.again} />
    {:else if !v}<div class="wait tall"></div>
    {:else if fresh}
      <section class="card ready"><Empty mood="think" title={t("In welcher Branche seid ihr?", "What trade are you in?")} text={t("Eine Bäckerei braucht andere Nachweise als ein Büro. Ich suche heraus, was für euch gilt, frage alle selbst danach und melde mich, bevor etwas abläuft.", "A bakery needs other proofs than an office. I find out what holds for you, ask everyone for it myself and get in touch before something runs out.")}>
        <button class="b p l" onclick={() => (trade = true)}>{t("Branche wählen", "Pick your trade")}</button>
        <button class="b q l" onclick={() => go("/proofs?new=1", true)}>{t("Nur etwas zum Lesen geben", "Only give something to read")}</button>
      </Empty></section>
      {#if v.ends.length}<Ends ends={v.ends} />{/if}
    {:else}
      {#if open.length}
        {#each groups as g (g.name)}
          <section class="card">
            <h2 class="ct"><Icon name={g.icon} />{g.name}</h2>
            <ul class="topics">
              {#each g.topics as x (key(x))}
                {@const s = g.steps ? step(x) : undefined}
                <li>
                  <button class="row" onclick={() => (picked = key(x))}><span class="mid"><b>{x.title}</b><small>{waiting(x)}</small></span><PeopleBeads {x} /></button>
                  {#if s}<button class="b" disabled={doing.now} aria-label="{s.label}: {x.title}" onclick={s.press}>{s.label}</button>{/if}
                </li>
              {/each}
            </ul>
            {#if g === groups.at(-1)}<p class="key" aria-hidden="true"><span><i class="ok"></i>{t("da", "there")}</span><span><i></i>{t("hat noch Zeit", "has time")}</span><span><i class="late"></i>{t("überfällig", "overdue")}</span></p>{/if}
          </section>
        {/each}
      {:else if v.topics.length}
        <section class="card"><Empty mood="happy" title={v.hidden ? t("Alles da, was du siehst", "All there that you see") : t("Alles da, für alle", "All there, for everyone")} text={!hr ? t("Ich melde mich, bevor etwas abläuft.", "I get in touch before something runs out.") : t("Kommt jemand zur Kontrolle, zeig einfach die Liste. Ich melde mich, bevor etwas abläuft.", "If someone comes to check, just show the list. I get in touch before something runs out.")} /></section>
      {/if}
      <div class="grid2">
        {#if there.length && open.length}
          <section class="card">
            <h2 class="ct"><Icon name="check" />{t("Vollständig", "Complete")}<span class="end">{num(there.length)}</span></h2>
            <div class="rows">{#each there as x (key(x))}<button class="row" onclick={() => (picked = key(x))}><i class="ok"></i><span class="mid"><b class="cut">{x.title}</b><small class="cut">{waiting(x)}</small></span><Icon name="arrow" size={13} /></button>{/each}</div>
          </section>
        {:else if there.length}
          <section class="card">
            <div class="rows">{#each there as x (key(x))}<button class="row" onclick={() => (picked = key(x))}><span class="mid"><b class="cut">{x.title}</b><small class="cut">{waiting(x)}</small></span><PeopleBeads {x} /></button>{/each}</div>
          </section>
        {/if}
        {#if v.ends.length}<Ends ends={v.ends} />{/if}
        {#if v.things.length}
          <section class="card">
            <h2 class="ct"><Icon name="key" />{t("Wer was hat", "Who has what")}</h2>
            <div class="rows">{#each v.things as k (k.person)}<a class="row" href="/people/{k.person}"><Avatar name={k.name} size={32} /><span class="mid"><b class="cut">{k.name}</b><small>{list(k.things.map((x) => x.name))}</small></span></a>{/each}</div>
          </section>
        {/if}
      </div>
      {#if hr}<p class="foot">{v.watch.trades.length ? t("Was hier steht, richtet sich nach eurer Branche.", "What stands here depends on your trade.") : t("Eure Branche kenne ich noch nicht.", "I do not know your trade yet.")} <button class="lk" onclick={() => (trade = true)}>{v.watch.trades.length ? t("Ändern", "Change") : t("Branche wählen", "Pick your trade")}</button></p>{/if}
    {/if}
  {/if}
</div>

{#if (trade || asked) && hr}<TradeSheet onclose={() => (asked ? back() : (trade = false))} ondone={all.again} />
{:else if enter}<ProofSheet person={enter.person} name={enter.name} mine={enter.person === me.more.id} kind={enter.kind} title={enter.title} people={staff.value?.people.filter((p) => p.stage === "here" || p.stage === "coming") ?? []} onclose={() => (enter = undefined)} ondone={all.again} />
{:else if change}<GiveSheet {me} id={change} onclose={() => (change = "")} ondone={all.again} />
{:else if holding}<HeldSheet topic={holding} onclose={back} ondone={all.again} />
{:else if giving && v}<GiveSheet {me} start={giving === "1" ? "" : giving} there={v.topics.map((x) => x.people[0]?.key ?? "").filter(Boolean)} onclose={back} ondone={all.again} />
{:else if adding && hr}<ProofSheet kind={adding === "1" ? "" : adding} people={staff.value?.people.filter((p) => p.stage === "here") ?? []} onclose={back} ondone={all.again} />
{:else if topic}
  <TopicSheet {topic} {hr} onclose={() => (picked = undefined)} ondone={all.again} onhold={() => go("/proofs?hold=" + topic!.id, true)} onchange={() => (change = topic!.id)} onenter={(m) => (enter = { person: m?.person, name: m?.name, kind: topic!.id, title: topic!.title })} />
{/if}

<style>
  .tall {
    height: 320px;
  }
  .topics {
    margin: 0 -12px;
  }
  .topics li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-right: 12px;
  }
  .topics .row {
    flex: 1;
    flex-wrap: wrap;
    min-height: 60px;
    gap: 8px 20px;
  }
  .topics .row .mid {
    flex: 1 1 16.25rem;
  }
  .topics .b {
    min-width: 6.5rem;
    justify-content: center;
  }
  .row .mid {
    display: grid;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
  i {
    flex: none;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 2px color-mix(in oklch, var(--ink) 38%, transparent);
  }
  .ok {
    background: var(--light);
    box-shadow: none;
  }
  .late {
    box-shadow: inset 0 0 0 3.5px var(--ink);
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin-top: 16px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .key span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .foot {
    padding: 10px 4px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .foot button {
    padding: 0;
    border: 0;
    background: none;
  }
  .gap {
    margin-top: 12px;
  }
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .tb {
    overflow-x: auto;
  }
  table {
    width: 100%;
    margin-top: 10px;
    border-collapse: collapse;
    font-variant-numeric: tabular-nums;
  }
  th,
  td {
    padding: 8px 16px 8px 0;
    border-bottom: 1px solid var(--field);
    text-align: left;
    vertical-align: top;
  }
  th {
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  :is(th, td):first-child {
    width: 28%;
  }
  .d {
    white-space: nowrap;
  }
  tr:last-child td {
    border-bottom: 0;
  }
  @media (max-width: 45em) {
    td {
      padding-right: 10px;
      font-size: var(--t-sm);
    }
    .topics .b {
      min-width: 0;
      min-height: 44px;
    }
    .chip {
      min-height: 44px;
    }
  }
  @media print {
    .off {
      display: none;
    }
    .listing .card {
      padding: 0;
      break-inside: avoid;
      background: none;
      color: #000;
    }
    .listing :is(th, td) {
      padding: 4px 12px 4px 0;
      border-color: #ccc;
      font-size: 11pt;
    }
  }
</style>
