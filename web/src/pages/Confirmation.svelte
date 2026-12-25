<script lang="ts">
  // A confirmation someone asked for, before it is one: whoever looks after
  // people reads it as it will go out, and says yes.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, day, Doing, first, go, t, tell, titled, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import { part } from "../words.ts";
  import { api } from "../api.ts";
  import Letterhead from "../parts/Letterhead.svelte";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const one = data(() => api.getConfirmation({ id }), ["confirmations", "people", "terms", "absences", "settings"]);
  const c = $derived(one.value), mine = $derived(c?.person === me.more.id), may = $derived(!!me.more.hr && !c?.mine && !c?.closed);
  titled(() => c?.title);
  const doing = new Doing();
  let words = $state<string>(), no = $state(false), why = $state("");
  const yes = () =>
    doing.do(async () => {
      const p = await api.handOutConfirmation({ id, words: words?.trim() || undefined });
      tell(mine ? t("Fertig.", "Done.") : t(`Bestätigt. ${first(c!.name)} hat sie jetzt in der Akte.`, `Confirmed. ${first(c!.name)} has it in the file now.`));
      void go("/papers/" + p.id, true);
    }, true);
  const close = () => doing.do(async () => (await api.closeConfirmation({ id, why: why.trim() || undefined }), tell(mine ? t("Zurückgenommen.", "Taken back.") : t("Gesagt. Die Antwort ist unterwegs.", "Said. The answer is on its way."), { undo: true }), go(mine ? "/me" : "/", true)), true);
  const draft = () => doing.do(async () => go("/papers/" + (await api.draftReference({ person: c!.person })).id), true);
</script>

<div class="page">
  {#if one.fault}<Lost fault={one.fault} again={one.again} to="/" all={t("Zur Startseite", "To the start page")} />
  {:else if !c}<div class="wait tall"></div>
  {:else}
    <header class="head">
      <p class="eyebrow"><a class="lk" href={mine ? "/me" : `/people/${c.person}`}>{mine ? t("Meine Akte", "My file") : c.name}</a>, {t("gefragt", "asked for")} {day(c.asked!)}</p>
      <h1 class="headline">{c.title}</h1>
      <p class="lead">{c.closed ? (c.answer ? `${c.by}: ${c.answer}` : t("Ist erledigt.", "Is done.")) : may ? t("Alles darin steht so in der Akte.", "All in it stands like that in the file.") : t("Wartet auf ein Ja. Danach liegt sie als PDF in deiner Akte.", "Waits for a yes. After that it is in your file as a PDF.")}</p>
    </header>
    <div class="cols">
      {#if c.for === "reference"}
        <section class="card"><p class="says">{t("Ein Zwischenzeugnis braucht Worte über die Arbeit. Den Rest trage ich aus der Akte ein.", "An interim reference needs words on the work. I fill in the rest from the file.")}</p></section>
      {:else}
        <article class="sheetp"><Letterhead /><h2>{c.title}</h2>
          {#if words !== undefined}<textarea class="in" aria-label={t("Text", "Text")} bind:value={words}></textarea>{:else}<Prose text={c.words} />{/if}
          {#if !c.closed}<p class="sig">{t("Ort, Tag und Name kommen mit dem Ja dazu.", "Place, day and name come with the yes.")}</p>{/if}
        </article>
      {/if}
      <div class="stack side">
        {#if doing.fault}<section class="card"><Fault fault={doing.fault} small /></section>{/if}
        {#each c.hints as h (h)}<section class="card"><p class="says">{h}</p></section>{/each}
        {#if c.closed}{#if c.paper}<section class="card"><a class="b p l" href="/papers/{c.paper}">{t("Zur Bescheinigung", "To the confirmation")}</a></section>{/if}
        {:else if may}
          <section class="card need">
            {#if no}
              <label class="field"><span>{t(`Warum nicht? ${first(c.name)} liest das.`, `Why not? ${first(c.name)} reads this.`)}</span><textarea rows="3" bind:value={why}></textarea></label>
              <div class="acts gap"><button class="b p l" disabled={doing.now || !why.trim()} onclick={close}>{t("Antworten", "Answer")}</button><button class="b q l" onclick={() => (no = false)}>{t("Zurück", "Back")}</button></div>
            {:else}
              <p class="t-title">{c.for === "reference" ? t(`${first(c.name)} möchte ein Zwischenzeugnis`, `${first(c.name)} would like an interim reference`) : t(`Für ${first(c.name)} aushändigen?`, `Hand it out to ${first(c.name)}?`)}</p>
              <p class="says gap">{c.for === "reference" ? t("Ich mache den Entwurf mit allen Angaben.", "I draft it with all the facts.") : t(`${first(c.name)} bekommt sofort Bescheid und kann sie weiterschicken. Darunter steht dein Name.`, `${first(c.name)} hears of it at once and can send it on. Your name stands under it.`)}</p>
              <div class="acts gap">
                {#if c.for === "reference"}<button class="b p l" disabled={doing.now} onclick={draft}>{t("Entwurf machen", "Draft it")}</button>
                {:else}<button class="b p l" disabled={doing.now} onclick={yes}><Icon name="check" size={14} />{t("Bestätigen und aushändigen", "Confirm and hand out")}</button>
                  {#if words === undefined}<button class="b l" onclick={() => (words = c!.words)}>{t("Text ändern", "Change the text")}</button>{/if}{/if}
                {#if !mine}<button class="b q l" onclick={() => (no = true)}>{t("Geht nicht", "Not possible")}</button>{/if}
              </div>
            {/if}
          </section>
        {/if}
        {#if mine && !c.closed}<section class="card"><p class="says small">{t("Brauchst du sie doch nicht?", "No longer needed?")}</p><div class="acts gap"><button class="b l" disabled={doing.now} onclick={close}>{t("Zurücknehmen", "Take it back")}</button></div></section>{/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .tall {
    height: 560px;
  }
  .sheetp {
    min-width: 0;
    padding: clamp(24px, 6cqi, 72px);
    border-radius: var(--r-card);
    background: light-dark(#fff, var(--surface));
    box-shadow: var(--shadow-lg);
    font-size: 0.9375rem;
    line-height: 1.65;
  }
  h2 {
    margin-bottom: 1em;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .sheetp textarea {
    min-height: 220px;
    line-height: 1.6;
    field-sizing: content;
  }
  .sig {
    margin-top: 2.4em;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .gap {
    margin-top: 12px;
  }
  @media (max-width: 67.5em) {
    .side {
      order: -1;
    }
  }
</style>
