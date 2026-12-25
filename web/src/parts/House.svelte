<script lang="ts">
  // How things are done here: type what you want to know, and if someone has
  // answered it before, it stands there at once. If not, one press asks.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, day, Doing, first, t, tell, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type HouseRule } from "../api.ts";
  import { looksAfter } from "./hr.ts";
  let { me }: { me: Me } = $props();
  const hr = $derived(!!me.more.hr);
  const rules = data(async () => (await api.listHouseRules({})).rules, ["questions"]);
  const asked = data(async () => (await api.listQuestions({})).questions, ["questions"]);
  const hrs = data(looksAfter, ["settings"]);
  const who = $derived(hrs.value?.length === 1 ? first(hrs.value[0]!.name) : t("das Personal", "HR"));
  let q = $state(""), all = $state(false);
  // The first letters of the longer words are enough to find what is meant.
  const stems = (s: string) => (s.toLowerCase().match(/\p{L}{4,}/gu) ?? []).filter((w) => !/^(darf|kann|wenn|dann|eine|mein|wird|muss|soll|habe|haben|nicht|oder|with|what|when|have|from|does)/.test(w)).map((w) => w.slice(0, 5));
  const found = $derived.by(() => {
    const want = stems(q);
    if (!want.length) return rules.value ?? [];
    const score = (r: HouseRule) => { const has = stems(r.question + " " + r.answer); return want.filter((w) => has.includes(w)).length; };
    return (rules.value ?? []).map((r) => [score(r), r] as const).filter(([n]) => n).sort((a, b) => b[0] - a[0]).map(([, r]) => r);
  });
  const asking = $derived(q.trim().length > 7);
  const shown = $derived(all || asking ? found : found.slice(0, 5));
  const doing = new Doing();
  const ask = () => doing.do(async () => (await api.askHR({ words: q }), (q = ""), tell(t(`Gefragt. Die Antwort steht dann auf deiner Startseite.`, `Asked. The answer will be on your start page.`), { undo: true })), true);
  const back = (id: string) => doing.do(async () => (await api.readAnswer({ id }), tell(t("Zurückgenommen.", "Taken back."), { undo: true })));

  // Answering, for who looks after people: with a word for everyone.
  let at = $state<string>(), answer = $state(""), keep = $state(false), rule = $state("");
  const begin = (id: string, words: string) => ((at = id), (answer = ""), (keep = false), (rule = words), (doing.fault = undefined));
  const say = () => doing.do(async () => (await api.answerQuestion({ id: at!, answer, rule: keep ? rule : undefined }), (at = undefined), tell(keep ? t("Beantwortet, und ab jetzt eine Hausregel.", "Answered, and a house rule from now on.") : t("Die Antwort ist unterwegs.", "The answer is on its way."), { undo: true })), true);
  let edit = $state.raw<{ id?: string }>(), title = $state(""), words = $state("");
  const change = (r?: HouseRule) => ((edit = { id: r?.id }), (title = r?.question ?? ""), (words = r?.answer ?? ""), (doing.fault = undefined));
  const save = () => doing.do(async () => (await api.keepHouseRule({ id: edit!.id, question: title, answer: words }), (edit = undefined), tell(t("Gilt ab jetzt.", "Holds from now on."), { undo: true })), true);
  const drop = (r: HouseRule) => doing.do(async () => (await api.dropHouseRule({ id: r.id }), tell(t("Hausregel gelöscht.", "Rule deleted."), { undo: true })));

  let box = $state<HTMLElement>();
  $effect(() => {
    if (rules.value && location.hash === "#house") box?.scrollIntoView({ block: "start" });
  });
</script>

{#snippet writing()}
  <form class="stack w" onsubmit={(e) => (e.preventDefault(), save())}>
    <label class="field"><span>{t("Was möchte jemand wissen?", "What would someone like to know?")}</span><input bind:value={title} maxlength="300" /></label>
    <label class="field"><span>{t("So machen wir das", "How we do it")}</span><textarea rows="3" bind:value={words}></textarea></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    <div class="acts"><button class="b p l" disabled={doing.now || !title.trim() || !words.trim()}>{t("Behalten", "Keep it")}</button><button type="button" class="b q l" onclick={() => (edit = undefined)}>{t("Abbrechen", "Cancel")}</button></div>
  </form>
{/snippet}

<section class="card" id="house" bind:this={box} class:need={hr && !!asked.value?.some((x) => x.person !== me.more.id)}>
  <h2 class="ct"><Icon name="home" />{t("So machen wir das hier", "How we do things here")}{#if hr && !edit}<button class="lk end" onclick={() => change()}>{t("Regel schreiben", "Write a rule")}</button>{/if}</h2>
  <div class="stack">
    {#each asked.value ?? [] as x (x.id)}
      {#if x.person === me.more.id}
        <div class="mine"><span><b>{x.words}</b><small>{t(`Gefragt ${day(x.asked)}, die Antwort kommt noch.`, `Asked ${day(x.asked)}, the answer is still to come.`)}</small></span><button class="b" disabled={doing.now} onclick={() => back(x.id)}>{t("Zurücknehmen", "Take it back")}</button></div>
      {:else}
        <div class="ask">
          <div class="whom"><Avatar name={x.name ?? ""} size={36} /><span><b>{x.name}</b><small>{day(x.asked)}</small></span></div>
          <p class="words">{x.words}</p>
          {#if at === x.id}
            <form class="stack" onsubmit={(e) => (e.preventDefault(), say())}>
              <!-- svelte-ignore a11y_autofocus -->
              <label class="field"><span>{t(`Deine Antwort an ${first(x.name ?? "")}`, `Your answer to ${first(x.name ?? "")}`)}</span><textarea rows="3" bind:value={answer} autofocus></textarea></label>
              <label class="check"><input type="checkbox" bind:checked={keep} /><span>{t("Gilt für alle: als Hausregel behalten", "Holds for everyone: keep it as a house rule")}</span></label>
              {#if keep}<label class="field"><span>{t("Die Frage, ohne Persönliches. Wer gefragt hat, steht nicht dabei.", "The question, without anything personal. It does not say who asked.")}</span><input bind:value={rule} maxlength="300" /></label>{/if}
              {#if doing.fault}<Fault fault={doing.fault} small />{/if}
              <div class="acts"><button class="b p l" disabled={doing.now || !answer.trim() || (keep && !rule.trim())}>{t("Antworten", "Answer")}</button><button type="button" class="b q l" onclick={() => (at = undefined)}>{t("Abbrechen", "Cancel")}</button></div>
            </form>
          {:else}<div class="acts"><button class="b p l" onclick={() => begin(x.id, x.words)}>{t("Antworten", "Answer")}</button></div>{/if}
        </div>
      {/if}
    {/each}
    {#if edit && !edit.id}{@render writing()}{/if}
    <input class="in" type="search" bind:value={q} placeholder={hr ? t("Regel suchen", "Find a rule") : t("Was möchtest du wissen?", "What would you like to know?")} aria-label={hr ? t("Regel suchen", "Find a rule") : t("Was möchtest du wissen?", "What would you like to know?")} />
    {#if shown.length}
      <ul class="rs">
        {#each shown as r (r.id)}
          <li>{#if edit?.id === r.id}{@render writing()}{:else}<details open={asking && shown.length < 3}><summary>{r.question}</summary>
            <p>{r.answer}</p><small>{r.by}, {day(r.at)}</small>
            {#if hr}<div class="acts"><button class="b" onclick={() => change(r)}>{t("Ändern", "Change")}</button><button class="b" disabled={doing.now} onclick={() => drop(r)}>{t("Löschen", "Delete")}</button></div>{/if}</details>{/if}</li>
        {/each}
      </ul>
      {#if shown.length < found.length}<button class="lk go" onclick={() => (all = true)}>{t(`Alle ${found.length} zeigen`, `Show all ${found.length}`)}</button>{/if}
    {:else if rules.value && !asking}<p class="says small">{hr ? t("Noch keine. Wenn du eine Frage beantwortest, kannst du die Antwort hier für alle behalten.", "None yet. When you answer a question you can keep the answer here for everyone.") : t("Schreib deine Frage. Was schon einmal beantwortet wurde, steht dann gleich hier.", "Write your question. What was answered before then stands right here.")}</p>{/if}
    {#if asking && !hr}
      <div class="acts"><button class="b l" class:p={!found.length} disabled={doing.now} onclick={ask}>{t(`${hrs.value?.length === 1 ? who : "Personal"} fragen`, `Ask ${who}`)}</button><p class="says small">{found.length ? t("Nicht die Antwort, die du suchst?", "Not the answer you are looking for?") : t("Dazu gibt es noch keine Regel.", "There is no rule on this yet.")}</p></div>
    {/if}
    {#if doing.fault && !at && !edit}<Fault fault={doing.fault} small />{/if}
  </div>
</section>

<style>
  .ct button {
    padding: 0;
    border: 0;
    background: none;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .mine,
  .ask {
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--field);
  }
  .mine {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .mine span,
  .whom span {
    display: grid;
    flex: 1 1 200px;
    min-width: 0;
  }
  .ask {
    display: grid;
    gap: 12px;
  }
  .whom {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .words {
    font-size: var(--t-lead);
    line-height: 1.45;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }
  .rs li {
    border-bottom: 1px solid var(--field);
  }
  .rs li:last-child {
    border-bottom: 0;
  }
  summary {
    display: flex;
    align-items: center;
    min-height: 44px;
    padding: 6px 0;
    font-weight: 500;
    cursor: pointer;
  }
  details p {
    line-height: 1.55;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  details small,
  details .acts {
    display: flex;
    margin: 6px 0 14px;
  }
  .go {
    justify-self: start;
  }
  .w {
    padding: 12px 0;
  }
</style>
