<script lang="ts">
  // One topic, person by person: where each stands, and the one thing that
  // helps. What concerns all of them is at the foot.
  import { Doing, first, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Topic } from "../api.ts";
  import { longDay } from "../words.ts";
  import { done, stand } from "./proofs.ts";
  type Mark = Topic["people"][number];
  let { topic, hr, onclose, ondone, onhold, onenter, onchange }: { topic: Topic; hr: boolean; onclose: () => void; ondone: () => void; onhold: () => void; onenter: (m?: Mark) => void; onchange: () => void } = $props();
  const doing = new Doing();
  const proof = $derived(topic.sort === "proof");
  const run = (f: () => Promise<unknown>, says?: string) => doing.do(async () => (await f(), says && tell(says, { undo: true }), ondone()), true);
  // A mail helps where the next step is the person's own.
  const asked = $derived(topic.people.filter((m) => !done(m) && !m.asks && !m.seen && (proof || !m.noAccount) && (topic.sort !== "held" || m.state === "said") && (hr || !proof)));
  const remind = () =>
    doing.do(async () => {
      const l = (await api.remindAbout({ topic: topic.id })).people;
      tell(l.length ? t(`Erinnert: ${l.map(first).join(", ")}.`, `Reminded: ${l.map(first).join(", ")}.`) : t("Heute ging schon eine Mail raus. Oder sie sind gerade nicht da.", "A mail went out today already. Or they are away right now."));
      onclose();
    }, true);
  const hold = $derived(topic.sort === "held" && topic.people.some((m) => !done(m) && m.state !== "said" && !m.starts));
</script>

<Sheet title={topic.title} {onclose}>
  <div class="stack">
    {#if topic.why}<p class="says">{topic.why}</p>{/if}
    <ul>
      {#each topic.people as m (m.person)}
        <li>
          <Avatar name={m.name} size={34} />
          <span class="mid"><a href="/people/{m.person}"><b>{m.name}</b></a><small class:late={m.state === "late"}>{m.asks ? t(`fragt: ${m.asks}`, `asks: ${m.asks}`) : m.starts && !done(m) ? t(`fängt am ${longDay(m.starts)} an`, `starts on ${longDay(m.starts)}`) : stand(m)}</small></span>
          {#if m.asks}<button class="b" disabled={doing.now} onclick={() => run(() => api.answerBriefing({ id: topic.id, person: m.person }), t(`Gut. ${first(m.name)} kann es jetzt bestätigen.`, `Good. ${first(m.name)} can confirm it now.`))}>{t("Geklärt", "Cleared up")}</button>
          {:else if !done(m) && m.seen}<button class="b" disabled={doing.now} onclick={() => run(() => api.keepProof({ person: m.person, kind: topic.id }), t("Eingetragen. In sechs Monaten melde ich mich wieder.", "Entered. I get in touch again in six months."))}>{t("Gesehen", "Seen")}</button>
          {:else if !done(m) && proof && hr}<button class="b" onclick={() => onenter(m)}>{t("Eintragen", "Enter it")}</button>
          {:else if !done(m) && !proof && !m.starts && (m.noAccount || m.key === "idcard")}<button class="b" disabled={doing.now} onclick={() => run(() => api.holdBriefing({ id: topic.id, people: [m.person], paper: true }), t("Eingetragen. Heb das unterschriebene Blatt auf.", "Entered. Keep the signed sheet."))}>{t("Auf Papier", "On paper")}</button>{/if}
        </li>
      {/each}
    </ul>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if hold}<button class="b p l" onclick={onhold}>{t("Stichpunkte ansehen", "See the points")}</button>{/if}
    {#if asked.length}<button class="b l" class:p={!hold} disabled={doing.now} onclick={remind}>{asked.length === 1 ? t(`${first(asked[0]!.name)} erinnern`, `Remind ${first(asked[0]!.name)}`) : t(`${asked.length} Leute erinnern`, `Remind ${asked.length} people`)}</button>{/if}
    {#if proof && hr}<button class="b l" onclick={() => onenter()}>{t("Für jemanden eintragen", "Enter it for someone")}</button>
    {:else if !proof && topic.mine}
      <button class="b l" onclick={onchange}>{t("Text ändern", "Change the text")}</button>
      <button class="b q l" disabled={doing.now} onclick={() => run(async () => (await api.endBriefing({ id: topic.id }), onclose()), t("Danach frage ich niemanden mehr. Wer es bestätigt hat, bleibt gespeichert.", "I ask nobody for it any more. Who confirmed it stays on record."))}>{t("Nicht mehr abfragen", "Stop asking")}</button>
    {/if}
  {/snippet}
</Sheet>

<style>
  li {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 56px;
    padding: 6px 0;
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  a:hover {
    text-decoration: underline;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .late {
    color: var(--ink);
    font-weight: 500;
  }
</style>
