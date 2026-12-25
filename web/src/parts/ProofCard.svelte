<script lang="ts">
  // A person's part of it: what they showed, what they confirmed, what they
  // were handed. Who leads them sees what they may do, not the papers.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, Doing, fileURL, first, go, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import { api, type Need } from "../api.ts";
  import { longDay } from "../words.ts";
  import ProofSheet from "./ProofSheet.svelte";
  import { stand, tables } from "./proofs.ts";
  import ThingsSheet from "./ThingsSheet.svelte";
  let { me, id, name }: { me: Me; id: string; name: string } = $props();
  const own = data(() => api.getPersonProofs({ person: id }), tables);
  const v = $derived(own.value);
  const mine = $derived(id === me.more.id), hr = $derived(!!me.more.hr);
  const have = $derived(v?.things.filter((x) => !x.back) ?? []);
  const lost = $derived(have.find((x) => x.wrong));
  const texts = $derived(v?.briefs ?? []);
  const open = $derived(texts.filter((n) => n.state !== "ok"));
  let sheet = $state<{ kind: string; title?: string }>(), hand = $state(at.query.has("hand"));
  // A mail or the start page asked for one: its sheet stands open.
  $effect(() => {
    const kind = at.query.get("proof");
    if (kind && v && !sheet) sheet = { kind, title: v.proofs.find((n) => n.id === at.query.get("for"))?.title };
  });
  const close = () => {
    sheet = undefined;
    hand = false;
    if (at.query.size) void go(at.path, true);
  };
  const doing = new Doing();
  const run = (f: () => Promise<unknown>, says: string) => doing.do(async () => (await f(), tell(says, { undo: true }), own.again()), true);
  const enter = (n?: Need) => (sheet = n ? { kind: n.topic === "own" || n.topic === "training" ? n.topic : n.topic, title: n.title } : { kind: "" });
  const more = (n: Need) => [
    ...(n.seen && !hr ? [] : [{ label: n.seen ? t("Noch einmal gesehen", "Seen once more") : t("Neuer ist da", "There is a new one"), press: () => enter(n) }]),
    ...(n.id ? [{ label: t("Löschen", "Delete"), press: () => void run(() => api.dropProof({ id: n.id! }), t("Gelöscht.", "Deleted.")), hint: t("Wenn es ein Versehen war", "If it was a mistake") }] : []),
  ];
</script>

{#if own.fault}<section class="card"><Fault fault={own.fault} again={own.again} small /></section>
{:else if v && (v.used || me.more.proofs)}
  <section class="card" id="proofs">
    <h2 class="ct"><Icon name="shield" />{t("Nachweise und Ausgegebenes", "Proofs and things handed out")}{#if hr || mine}<button class="lk end" onclick={() => enter()}>{t("Nachweis dazu", "Add a proof")}</button>{/if}</h2>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {#if !hr && !mine && v.may.length}<div class="acts tags">{#each v.may as x (x)}<span class="tag"><Icon name="check" size={12} />{x}</span>{/each}</div>{/if}
    {#if v.proofs.length}
      <ul>
        {#each v.proofs as n (n.topic + n.id + n.title)}
          <li>
            <i class:ok={n.state === "ok"} class:late={n.state === "late"}></i>
            <span class="mid"><b>{n.title}</b><small>{stand(n)}</small></span>
            {#if n.file}<a class="b q round" href={fileURL(+n.file)} target="_blank" rel="noreferrer" aria-label={t(`${n.title} öffnen`, `Open ${n.title}`)}><Icon name="open" size={14} /></a>{/if}
            {#if n.state !== "ok" && (!n.seen || hr)}<button class="b" onclick={() => enter(n)}>{n.seen ? t("Gesehen", "Seen") : mine ? t("Schicken", "Send it") : t("Eintragen", "Enter it")}</button>
            {:else if n.id && (hr || !n.seen)}<Menu items={more(n)} label={t(`Mehr zu ${n.title}`, `More about ${n.title}`)} class="b q round"><Icon name="dots" size={14} /></Menu>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if texts.length}
      <details>
        <summary><i class:ok={!open.length}></i><span>{open.length ? t(`${texts.length - open.length} von ${texts.length} Texten bestätigt`, `${texts.length - open.length} of ${texts.length} texts confirmed`) : t(`Alle ${texts.length} Texte bestätigt`, `All ${texts.length} texts confirmed`)}</span>{#if mine && open.length}<a class="b" href="/read">{t("Lesen", "Read")}</a>{/if}</summary>
        <ul>{#each texts as n (n.topic)}<li class="t"><span class="mid"><a href="/read/{n.topic}">{n.title}</a><small>{stand(n)}</small></span></li>{/each}</ul>
      </details>
    {/if}
    <h3>{t("Ausgegeben", "Handed out")}{#if !mine || hr}<button class="lk" onclick={() => (hand = true)}>{t("Etwas ausgeben", "Hand something out")}</button>{/if}</h3>
    {#if lost}<p class="says small">{t(`${first(name)} schreibt: „${lost.wrong}“`, `${first(name)} writes: “${lost.wrong}”`)}</p>{/if}
    {#each have as x (x.id)}
      <div class="thing"><Icon name="key" size={15} /><span class="mid"><b>{x.name}</b><small>{t(`seit ${longDay(x.given)}`, `since ${longDay(x.given)}`)}{x.said ? "" : x.wrong ? "" : t(", noch nicht bestätigt", ", not confirmed yet")}</small></span>{#if !mine || hr}<button class="b" disabled={doing.now} aria-label={t(`${x.name} ist zurück`, `${x.name} is back`)} onclick={() => run(() => api.takeThingsBack({ person: id, ids: [x.id] }), t(`${x.name} ist zurück.`, `${x.name} is back.`))}>{t("Ist zurück", "Is back")}</button>{/if}</div>
    {:else}<p class="mute small">{t("Schlüssel, Kleidung, Handy: Was jemand bekommt, steht hier, und beim Abschied fehlt nichts.", "Keys, clothes, a phone: what someone gets stands here, and nothing is missing at the farewell.")}</p>{/each}
    {#if mine && !hr && have.some((x) => !x.said && !x.wrong)}<div class="acts yes"><button class="b p" disabled={doing.now} onclick={() => run(() => api.confirmThings({}), t("Danke.", "Thank you."))}>{t("Ja, habe ich bekommen", "Yes, I got it")}</button></div>{/if}
  </section>
{/if}
{#if sheet}<ProofSheet person={id} {name} {mine} kind={sheet.kind} title={sheet.title} onclose={close} ondone={own.again} />{/if}
{#if hand && (!mine || hr)}<ThingsSheet person={id} {name} onclose={close} ondone={own.again} />{/if}

<style>
  li,
  .thing {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
  }
  .small {
    font-size: var(--t-sm);
  }
  i {
    flex: none;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 2px color-mix(in oklch, var(--ink) 38%, transparent);
  }
  .late {
    box-shadow: inset 0 0 0 3.5px var(--ink);
  }
  .ok {
    background: var(--light);
    box-shadow: none;
  }
  .thing > :global(svg) {
    color: var(--t2);
  }
  summary {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    cursor: pointer;
    list-style: none;
  }
  summary span {
    flex: 1;
    font-weight: 500;
  }
  summary::after {
    content: "";
    width: 7px;
    height: 7px;
    margin: 0 6px;
    border: solid var(--mute);
    border-width: 0 1.5px 1.5px 0;
    rotate: 45deg;
    transition: rotate var(--d1) var(--ease);
  }
  details[open] summary::after {
    rotate: 225deg;
  }
  .t {
    min-height: 44px;
    padding-left: 26px;
  }
  .t a:hover {
    text-decoration: underline;
  }
  .tags {
    margin-bottom: 8px;
  }
  .yes {
    margin-top: 10px;
  }
  .ct button,
  h3 button {
    padding: 0;
    border: 0;
    background: none;
  }
  h3 {
    display: flex;
    justify-content: space-between;
    margin: 18px 0 8px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
</style>
