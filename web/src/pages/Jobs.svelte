<script lang="ts">
  // The jobs to fill, and where everyone who applied stands.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, data, day, go, t, talk, type Me } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Job } from "../api.ts";
  import JobSheet from "../parts/JobSheet.svelte";
  let { me }: { me: Me } = $props();
  const jobs = data(() => api.listJobs({}), ["jobs", "applicants"]);
  const all = $derived(jobs.value?.jobs ?? []);
  const open = $derived(all.filter((j) => j.state === "open")), drafts = $derived(all.filter((j) => j.state === "draft")), closed = $derived(all.filter((j) => j.state === "closed"));
  const fresh = $derived(all.reduce((a, j) => a + (j.stages?.new ?? 0), 0));
  let making = $state(at.query.has("new"));
  const stages: [string, string][] = [["new", t("neu", "new")], ["talk", t("im Gespräch", "in talks")], ["offer", t("mit Angebot", "with an offer")]];
</script>

{#snippet tile(j: Job)}
  <a class="card job" href="/jobs/{j.id}">
    <div><p class="t-title">{j.title}</p><p class="t2 small">{[j.place, j.hours, j.pay].filter(Boolean).join(", ")}</p></div>
    {#if j.state === "draft"}<p class="says small">{t("Noch nicht veröffentlicht.", "Not published yet.")}{#if j.notes?.length}{" "}{t("Ein Hinweis dazu wartet.", "There is a note on it.")}{/if}</p>
    {:else}
      <div class="st">{#each stages as [k, w] (k)}<span class:zero={!j.stages?.[k]}><b>{j.stages?.[k] ?? 0}</b><small>{w}</small></span>{/each}</div>
      {#if j.opened}<p class="mute small">{t(`Online seit ${day(j.opened)}`, `Online since ${day(j.opened)}`)}</p>{/if}
    {/if}
  </a>
{/snippet}

<div class="page">
  <header class="head headrow">
    <div>
      <p class="eyebrow">{t("Bewerbungen", "Hiring")}</p>
      <h1 class="headline">{!jobs.value ? " " : !open.length ? t("Gerade sucht ihr niemanden.", "You are not looking for anyone.") : fresh ? (fresh === 1 ? t("Eine Bewerbung ist neu.", "One application is new.") : t(`${fresh} Bewerbungen sind neu.`, `${fresh} applications are new.`)) : t("Alle haben eine Antwort.", "Everyone has an answer.")}</h1>
    </div>
    {#if me.more.hr || me.more.lead}
      <div class="acts">
        <button class="b l" onclick={() => talk.begin(undefined, t("Schreib eine Stelle aus für ", "Write a job ad for "))}><Icon name="ai" size={14} />{t("Schreiben lassen", "Have it written")}</button>
        <button class="b p l" onclick={() => (making = true)}><Icon name="plus" size={14} />{t("Neue Stelle", "New job")}</button>
      </div>
    {/if}
  </header>
  {#if jobs.fault}<Fault fault={jobs.fault} again={jobs.again} />
  {:else if !jobs.value}<div class="grid2"><div class="wait tall"></div><div class="wait tall"></div></div>
  {:else if !all.length}
    <section class="card"><Empty mood="think" title={t("Wen braucht ihr?", "Who do you need?")} text={t("Sag in einem Satz, wen ihr sucht. Ich schreibe die Anzeige, du liest sie und veröffentlichst sie. Bewerbungen kommen dann hierher.", "Say in one sentence who you are looking for. I write the ad, you read and publish it. Applications come here.")}><button class="b p l" onclick={() => talk.begin(undefined, t("Wir suchen ", "We are looking for "))}>{t("Erzählen", "Tell me")}</button></Empty></section>
  {:else}
    <div class="grid2">{#each [...open, ...drafts] as j (j.id)}{@render tile(j)}{/each}</div>
    {#if closed.length}<details class="card"><summary>{t(`${closed.length} geschlossen`, `${closed.length} closed`)}</summary><div class="rows gap">{#each closed as j (j.id)}<a class="row" href="/jobs/{j.id}"><span class="mid">{j.title}</span></a>{/each}</div></details>{/if}
    {#if open.length}<p class="mute small"><a class="lk" href="/join" target="_blank">{t("So sehen es Bewerber", "What applicants see")}</a></p>{/if}
  {/if}
</div>
{#if making}<JobSheet onclose={() => (making = false)} ondone={(j) => go("/jobs/" + j.id)} />{/if}

<style>
  .tall {
    height: 200px;
  }
  .job {
    display: grid;
    gap: 18px;
  }
  .st {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 12px;
  }
  .st span {
    display: grid;
  }
  .st b {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.1;
  }
  .st small {
    color: var(--t2);
  }
  .zero {
    opacity: 0.45;
  }
  summary {
    color: var(--t2);
    cursor: pointer;
  }
  .gap {
    margin-top: 10px;
  }
</style>
