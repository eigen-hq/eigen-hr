<script lang="ts">
  // A briefing someone holds: the points to talk about, and afterwards who was
  // there. Each of them confirms it on their own start page.
  import { data, Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Topic } from "../api.ts";
  import { iso, longDay } from "../words.ts";
  let { topic, onclose, ondone }: { topic: Topic; onclose: () => void; ondone?: () => void } = $props();
  const text = data(() => api.getBriefing({ id: topic.id }), []);
  const today = iso(new Date());
  // Whoever has not started yet was not there.
  // svelte-ignore state_referenced_locally
  let there = $state.raw(topic.people.filter((m) => !["ok", "said"].includes(m.state) && !m.starts).map((m) => m.person));
  let day = $state(today), paper = $state(false);
  const who = $derived(there.length === 1 ? first(topic.people.find((m) => m.person === there[0])?.name ?? "") : t(`${there.length} Leuten`, `${there.length} people`));
  const flip = (id: string) => (there = there.includes(id) ? there.filter((x) => x !== id) : [...there, id]);
  const doing = new Doing();
  const held = () =>
    doing.do(async () => {
      await api.holdBriefing({ id: topic.id, people: there, day: day === today ? undefined : day, paper: paper || undefined });
      tell(paper ? t("Eingetragen. Heb das unterschriebene Blatt auf.", "Entered. Keep the signed sheet.") : t("Eingetragen. Alle, die dabei waren, bestätigen es kurz selbst.", "Entered. Everyone who was there confirms it themselves."), { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={topic.title} wide {onclose}>
  <div class="stack">
    {#if text.fault}<Fault fault={text.fault} again={text.again} small />
    {:else if !text.value}<div class="wait tall"></div>
    {:else}
      <p class="says">{t("Zehn Minuten reichen, am besten dort, wo ihr arbeitet. Zeig, was du sagst, und frag am Ende nach.", "Ten minutes are enough, best where you work. Show what you say, and ask at the end.")}</p>
      {#if text.value.words}<article><Prose text={text.value.words} /></article>{/if}
      <h3>{t("Wer war dabei?", "Who was there?")}</h3>
      <div class="acts" role="group" aria-label={t("Wer war dabei?", "Who was there?")}>
        {#each topic.people as m (m.person)}<button class="chip" aria-pressed={there.includes(m.person)} onclick={() => flip(m.person)}>{first(m.name)}</button>{/each}
      </div>
      <div class="pair">
        <label class="field"><span>{t("Wann war es?", "When was it?")}</span><input type="date" bind:value={day} max={today} /></label>
        <label class="check"><input type="checkbox" bind:checked={paper} /><span>{t("Sie haben auf Papier unterschrieben", "They signed on paper")}</span></label>
      </div>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !there.length} onclick={held}>{!there.length ? t("Wähle, wer dabei war", "Choose who was there") : day === today ? t(`Heute mit ${who} besprochen`, `Talked about with ${who} today`) : t(`Am ${longDay(day)} mit ${who} besprochen`, `Talked about with ${who} on ${longDay(day)}`)}</button>
    <a class="b l" href="/read/{topic.id}">{t("Zum Ausdrucken", "To print")}</a>
  {/snippet}
</Sheet>

<style>
  .tall {
    height: 320px;
  }
  article {
    padding: 20px 22px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.55;
  }
  h3 {
    margin-top: 10px;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pair {
    align-items: end;
  }
  .check {
    min-height: 40px;
    align-items: center;
  }
  @media (max-width: 720px) {
    .chip {
      min-height: 44px;
    }
  }
</style>
