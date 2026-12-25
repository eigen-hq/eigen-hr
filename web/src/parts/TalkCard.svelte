<script lang="ts">
  // Somebody's talks on their page: what is under way, what is still open from
  // them, and the way to one, the yearly one or any other. Who may not read more
  // sees when the last one was.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, daysTo, Doing, first, go, t, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Point } from "../api.ts";
  import { told } from "../back.ts";
  import { clock, dayName, iso, longDay, minutes } from "../words.ts";
  import Points from "./Points.svelte";
  import Thoughts from "./Thoughts.svelte";
  let { me, id }: { me: Me; id: string } = $props();
  const own = data(() => api.getOneOnOnes({ person: id }), ["talks", "people", "settings"]);
  const v = $derived(own.value), mine = $derived(id === me.more.id);
  /** What the two still have before them, from the talk before. */
  const open = $derived([...(v?.before.flatMap((x) => x.points.filter((p) => !p.done)) ?? []), ...(v?.open ?? [])]);
  const shows = $derived(!!v && ((mine && !!v.ask?.length) || v.can || v.may || !!v.last || !!v.now.length || !!v.before.length || !!v.open.length));
  const who = (p: Point) => (p.who === "company" ? t("die Firma", "the company") : first((p.who === "person" ? v?.name : v?.with) ?? ""));
  const other = (x: { person: string; name: string; leadName: string }) => first(x.person === me.more.id ? x.leadName : x.name);
  const stands = (x: NonNullable<typeof v>["now"][number]) =>
    x.state === "asked" ? (x.turn ? t("Wartet auf einen Tag von dir", "Waits for a day from you") : t(`${other(x)} sucht einen Tag`, `${other(x)} is looking for a day`))
    : x.state === "said" ? (x.turn ? t("Wartet auf dein „Passt so“", "Waits for your “Fine like this”") : t(`${other(x)} liest, was ihr vereinbart habt`, `${other(x)} reads what you agreed on`))
    : x.day ? (daysTo(x.day) < 0 ? t(`War am ${longDay(x.day)}`, `Was on ${longDay(x.day)}`) : `${dayName(x.day)}, ${longDay(x.day)}${x.at ? t(` um ${clock(x.at)} Uhr`, ` at ${clock(x.at)}`) : ""}`) : "";
  const doing = new Doing();
  const ask = (w: { id: string; name: string }) =>
    doing.do(async () => {
      const x = await api.askForOneOnOne({ with: w.id });
      told(t(`${first(w.name)} weiß Bescheid und schlägt dir einen Tag vor.`, `${first(w.name)} knows and proposes a day to you.`), () => api.dropOneOnOne({ id: x.id }));
      own.again();
    }, true);
  const propose = () => doing.do(async () => go("/oneonone/" + (await api.proposeOneOnOne({ person: id, yearly: true })).id), true);
  const under = $derived(!!v?.now.some((x) => x.yearly && x.state !== "said")), another = $derived(!!v?.now.some((x) => !x.yearly && x.state !== "said"));
  // Any other talk: a day, a time if one likes, and what it is about, so nobody worries.
  let plain = $state(false), day = $state(""), time = $state(""), about = $state("");
  const talk = () =>
    doing.do(async () => {
      const x = await api.proposeOneOnOne({ person: id, day, at: minutes(time) || undefined, about: about.trim() || undefined });
      plain = false;
      told(t(`${first(x.name)} bekommt eine Mail. Passt der Tag nicht, kommt ein anderer Vorschlag.`, `${first(x.name)} gets a mail. If the day does not suit, another one comes back.`), () => api.dropOneOnOne({ id: x.id }));
      own.again();
    }, true);
  // What comes to mind long before the yearly talk.
  let kept = $state("");
  const asks = $derived([
    ["well", t("Was läuft gut?", "What goes well?")],
    ["change", t("Was soll anders werden?", "What should change?")],
    ["next", mine ? t("Was möchtest du lernen oder als Nächstes machen?", "What would you like to learn or do next?") : t(`Was könnte ${first(v?.name ?? "")} lernen oder als Nächstes machen?`, `What could ${first(v?.name ?? "")} learn or do next?`)],
  ] as const);
  const partner = $derived(first((mine ? v?.with : v?.name) ?? ""));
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
    {:else if plain}
      <form class="talk part" onsubmit={(e) => (e.preventDefault(), talk())}>
        <!-- svelte-ignore a11y_autofocus -->
        <label class="field"><span>{t("An welchem Tag?", "On which day?")}</span><input type="date" bind:value={day} min={iso(new Date())} required autofocus /></label>
        <label class="field"><span>{t("Um wie viel Uhr?", "At what time?")} <small>{t("wenn du magst", "if you like")}</small></span><input type="time" step="300" bind:value={time} /></label>
        <label class="field all"><span>{t("Worum geht es?", "What is it about?")} <small>{t(`${partner} liest es und muss nicht rätseln`, `${partner} reads it and need not guess`)}</small></span><input bind:value={about} maxlength="200" /></label>
        <div class="acts all"><button class="b p l" disabled={doing.now}>{t(`${partner} den Tag vorschlagen`, `Propose the day to ${partner}`)}</button><button type="button" class="b q l" onclick={() => (plain = false)}>{t("Zurück", "Back")}</button></div>
      </form>
    {:else if (v.can && !under) || (v.may && !another)}
      <div class="acts part">
        {#if v.may && !another}<button class="b l" onclick={() => (plain = true)}>{t(`Mit ${partner} sprechen`, `Talk with ${partner}`)}</button>{/if}
        {#if v.can && !under}<button class={v.may && !another ? "b q l" : "b l"} disabled={doing.now} onclick={propose}>{t("Das jährliche Gespräch vorschlagen", "Propose the yearly talk")}</button>{/if}
      </div>
    {/if}
    {#if v.due}<p class="says part">{v.due}</p>{/if}
    {#if v.due && (mine || v.can)}
      <details><summary>{v.ahead ? t("Deine Notizen für das jährliche Gespräch", "Your notes for the yearly talk") : t("Schon etwas für das jährliche Gespräch notieren", "Note something for the yearly talk already")}</summary>
        <div class="part"><Thoughts {asks} start={v.ahead} other={partner} bind:kept own={t("Das liest nur du. Ich lege es zum nächsten Gespräch.", "Only you read this. I put it with the next talk.")} reads={t(`${partner} kann es lesen, sobald der Tag feststeht.`, `${partner} can read it once there is a day.`)} keep={(m) => api.keepThoughts({ person: id, ...m })} /><p class="mute small" aria-live="polite">{kept}</p></div>
      </details>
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
  .talk {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
    gap: 14px 20px;
  }
  .talk .all {
    grid-column: 1 / -1;
  }
</style>
