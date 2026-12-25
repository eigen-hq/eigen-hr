<script lang="ts">
  // Somebody's talks on their page: what is under way, what is still open from
  // them, and the way to one. Who may not read more sees when the last one was.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, daysTo, Doing, first, go, t, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Point } from "../api.ts";
  import { told } from "../back.ts";
  import { dayName, longDay } from "../words.ts";
  import Points from "./Points.svelte";
  let { me, id }: { me: Me; id: string } = $props();
  const own = data(() => api.getOneOnOnes({ person: id }), ["talks", "people", "settings"]);
  const v = $derived(own.value), mine = $derived(id === me.more.id);
  /** What the two still have before them, from the talk before. */
  const open = $derived([...(v?.before.flatMap((x) => x.points.filter((p) => !p.done)) ?? []), ...(v?.open ?? [])]);
  const shows = $derived(!!v && ((mine && !!v.ask?.length) || v.can || !!v.last || !!v.now.length || !!v.before.length || !!v.open.length));
  const who = (p: Point) => (p.who === "company" ? t("die Firma", "the company") : first((p.who === "person" ? v?.name : v?.with) ?? ""));
  const other = (x: { person: string; name: string; leadName: string }) => first(x.person === me.more.id ? x.leadName : x.name);
  const stands = (x: NonNullable<typeof v>["now"][number]) =>
    x.state === "asked" ? (x.turn ? t("Wartet auf einen Tag von dir", "Waits for a day from you") : t(`${other(x)} sucht einen Tag`, `${other(x)} is looking for a day`))
    : x.state === "said" ? (x.turn ? t("Wartet auf dein „Passt so“", "Waits for your “Fine like this”") : t(`${other(x)} liest, was ihr vereinbart habt`, `${other(x)} reads what you agreed on`))
    : x.day ? (daysTo(x.day) < 0 ? t(`War am ${longDay(x.day)}`, `Was on ${longDay(x.day)}`) : `${dayName(x.day)}, ${longDay(x.day)}`) : "";
  const doing = new Doing();
  const ask = (w: { id: string; name: string }) =>
    doing.do(async () => {
      const x = await api.askForOneOnOne({ with: w.id });
      told(t(`${first(w.name)} weiß Bescheid und schlägt dir einen Tag vor.`, `${first(w.name)} knows and proposes a day to you.`), () => api.dropOneOnOne({ id: x.id }));
      own.again();
    }, true);
  const propose = () => doing.do(async () => go("/oneonone/" + (await api.proposeOneOnOne({ person: id })).id), true);
  const free = $derived(v?.ask?.filter((w) => !v!.now.some((x) => x.lead === w.id && x.state !== "said")) ?? []);
</script>

{#if own.fault}<section class="card"><Fault fault={own.fault} again={own.again} small /></section>
{:else if v && shows}
  <section class="card" id="talks">
    <h2 class="ct"><Icon name="chat" />{mine ? t("Zeit zum Reden", "Time to talk") : t("Gespräche", "Talks")}{#if v.last}<span class="end">{t(`zuletzt am ${longDay(v.last)}`, `last on ${longDay(v.last)}`)}</span>{/if}</h2>
    {#if v.now.length}
      <div class="rows">{#each v.now as x (x.id)}<a class="row" href="/oneonone/{x.id}"><Icon name={x.turn && x.state !== "set" ? "todo" : "calendar"} size={16} /><span class="mid"><b>{t(`Gespräch mit ${other(x)}`, `Talk with ${other(x)}`)}</b><small>{stands(x)}</small></span><Icon name="arrow" size={14} /></a>{/each}</div>
    {/if}
    {#if open.length}<div class="part"><p class="small t2">{v.before.length ? t("Das ist noch offen", "This is still open") : t("Das wünschen sich die beiden noch", "This the two still wish for")}</p><Points points={open} {who} ondone={own.again} /></div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {#if mine && free.length}
      {#if !v.now.length && !open.length}<p class="says">{t("Du möchtest etwas loswerden? Ein Grund ist nicht nötig, ein Klick genügt.", "Something on your mind? You need no reason, one press is enough.")}</p>{/if}
      <div class="acts part">{#each free as w (w.id)}<button class="b l" disabled={doing.now} onclick={() => ask(w)}>{t(`Ich möchte mit ${first(w.name)} sprechen`, `I would like to talk with ${first(w.name)}`)}</button>{/each}</div>
    {:else if v.can && !v.now.length}
      {#if !v.last}<p class="says">{t(`Mit ${first(v.name)} habt ihr hier noch kein Gespräch eingetragen. Ich melde mich, wenn es Zeit ist.`, `There is no talk with ${first(v.name)} here yet. I tell you when it is time.`)}</p>{/if}
      <div class="acts part"><button class="b l" disabled={doing.now} onclick={propose}>{t("Jetzt ein Gespräch vorschlagen", "Propose a talk now")}</button></div>
    {/if}
    {#if v.before.length}
      <details><summary>{v.before.length === 1 ? t("Das letzte Gespräch", "The last talk") : t(`${v.before.length} Gespräche bisher`, `${v.before.length} talks so far`)}</summary>
        <div class="rows">{#each v.before as x (x.id)}<a class="row" href="/oneonone/{x.id}"><span class="mid"><b>{longDay(x.day!)}</b><small>{t(`mit ${other(x)}`, `with ${other(x)}`)}{x.points.length ? (x.points.length === 1 ? t(", ein Punkt", ", one point") : t(`, ${x.points.length} Punkte`, `, ${x.points.length} points`)) : t(", nichts Festes vereinbart", ", nothing firm agreed")}</small></span><Icon name="arrow" size={14} /></a>{/each}</div>
      </details>
    {/if}
    <p class="mute small part">{v.says}</p>
  </section>
{/if}

<style>
  .row .mid {
    display: grid;
  }
  .row b {
    font-weight: 500;
  }
  .row > :global(svg) {
    color: var(--t2);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .part {
    margin-top: 16px;
  }
  .part > .t2 {
    margin-bottom: 12px;
  }
  .ct + .part {
    margin-top: 0;
  }
  details {
    margin-top: 12px;
  }
</style>
