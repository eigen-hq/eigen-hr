<script lang="ts">
  // What waits to be read, one text after the other, or one text to look up or
  // print. The yes is the reader's own, and so is the question.
  import { tick } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, fileURL, go, t, tell, titled } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import { api, type Told } from "../api.ts";
  import { longDay, part } from "../words.ts";
  import { tables } from "../parts/proofs.ts";
  const id = part(1) || undefined;
  const all = data(async () => (id ? [await api.getBriefing({ id })] : (await api.getReading({})).texts), tables);
  let later = $state.raw<string[]>([]), read = $state(0), asking = $state(false), question = $state("");
  // Asked about something: it comes back once it was answered.
  const left = $derived(all.value?.filter((x) => id || (!later.includes(x.id) && !x.mine?.asks)) ?? []);
  const x = $derived<Told | undefined>(left[0]);
  titled(() => x?.title ?? t("Zum Lesen", "To read"));
  const mine = $derived(x?.mine);
  const waits = $derived(!!mine && (x!.held ? mine.state === "said" : mine.state !== "ok"));
  const doing = new Doing();
  // The next text begins at its title, for the eyes and for a screen reader.
  async function top() {
    await tick();
    const h = document.querySelector<HTMLElement>("h1");
    h?.scrollIntoView({ block: "center" });
    h?.focus({ preventScroll: true });
  }
  const yes = () =>
    doing.do(async () => {
      await api.confirmBriefing({ id: x!.id });
      read++;
      if (!id) all.set(all.value!.filter((y) => y.id !== x!.id));
      else await all.again();
      await top();
    }, true);
  const ask = () =>
    doing.do(async () => {
      const at = x!.id;
      await api.askAboutBriefing({ id: at, question });
      tell(t("Deine Frage ist unterwegs. Danach kannst du es bestätigen.", "Your question is on its way. Then you can confirm it."), { undo: true });
      later = [...later, at];
      asking = false;
      question = "";
      if (id) void go("/");
    }, true);
</script>

<div class="page">
  {#if all.fault}<Fault fault={all.fault} again={all.again} />
  {:else if !all.value}<div class="wait tall"></div>
  {:else if !x}
    <h1 class="vh" tabindex="-1">{t("Zum Lesen", "To read")}</h1>
    <section class="card"><Empty mood="happy" title={read ? t("Danke, das war alles", "Thank you, that was all") : t("Nichts zu lesen", "Nothing to read")} text={read ? t("Was du bestätigt hast, findest du in deiner Akte wieder.", "What you confirmed is in your file.") : t("Wenn es etwas gibt, steht es auf deiner Startseite.", "When there is something, it stands on your start page.")}><button class="b p l" onclick={() => go("/")}>{t("Zum heutigen Tag", "To today")}</button></Empty></section>
  {:else}
    {#key x.id}
      <header class="head">
        <p class="eyebrow">{!id && left.length + read > 1 ? t(`${read + 1} von ${left.length + read}`, `${read + 1} of ${left.length + read}`) : x.held ? t("Unterweisung", "Briefing") : t("Zum Lesen", "To read")}{x.byWho && !x.held ? t(`, von ${x.byWho}`, `, from ${x.byWho}`) : ""}</p>
        <h1 class="headline" tabindex="-1">{x.title}</h1>
        {#if waits && x.due && mine?.due && mine.state === "open"}<p class="lead">{t(`Bitte bis ${longDay(mine.due)}.`, `Please by ${longDay(mine.due)}.`)}</p>{/if}
        {#if mine?.state === "said"}<p class="lead">{t(`Am ${longDay(mine.on ?? "")} habt ihr das zusammen besprochen. Hier steht noch einmal, worum es ging.`, `You went through this together on ${longDay(mine.on ?? "")}. Here is once more what it was about.`)}</p>{/if}
      </header>
      <div class="cols">
        <article class="sheetp">
          {#if x.words}<Prose text={x.words} />{/if}
          {#if x.file}<a class="b l" href={fileURL(+x.file)} target="_blank" rel="noreferrer"><Icon name="open" size={14} />{t("Datei öffnen", "Open the file")}</a>{/if}
          <div class="sign" aria-hidden="true"><p>{t("Gelesen und verstanden:", "Read and understood:")}</p>{#each { length: 12 } as _, i (i)}<p><span>{t("Name", "Name")}</span><span>{t("Datum", "Date")}</span><span>{t("Unterschrift", "Signature")}</span></p>{/each}</div>
        </article>
        <div class="stack side">
          {#if waits}
            <section class="card need">
              {#if asking}
                <form class="stack" onsubmit={(e) => (e.preventDefault(), question.trim() && ask())}>
                  <!-- svelte-ignore a11y_autofocus -->
                  <label class="field"><span>{t("Was ist unklar?", "What is unclear?")}</span><textarea bind:value={question} autofocus rows="3"></textarea></label>
                  <div class="acts"><button class="b p l" disabled={doing.now || !question.trim()}>{t("Fragen", "Ask")}</button><button type="button" class="b q l" onclick={() => (asking = false)}>{t("Zurück", "Back")}</button></div>
                </form>
              {:else}
                <p class="t-title">{x.held ? t("Warst du dabei, und war alles klar?", "Were you there, and was all clear?") : t("Alles klar?", "All clear?")}</p>
                <p class="says">{mine?.asks ? t("Deine Frage ist noch offen. Ist sie geklärt, bestätige es hier.", "Your question is still open. Once it is cleared up, confirm it here.") : t("Lies in Ruhe. Ist etwas unklar, frag erst, das ist besser als ein schnelles Ja.", "Take your time. If something is unclear, ask first, that is better than a quick yes.")}</p>
                <div class="acts"><button class="b p l" disabled={doing.now} onclick={yes}>{x.held ? t("Ja, verstanden", "Yes, understood") : t("Gelesen und verstanden", "Read and understood")}</button><button class="b l" onclick={() => (asking = true)}>{t("Ich habe eine Frage", "I have a question")}</button></div>
              {/if}
              {#if doing.fault}<Fault fault={doing.fault} small />{/if}
            </section>
          {:else if mine}<section class="card"><p class="done">{#if mine.state === "ok"}<Icon name="check" size={16} />{/if}{mine.state === "ok" ? t(`Du hast es am ${longDay(mine.on ?? "")} bestätigt.`, `You confirmed it on ${longDay(mine.on ?? "")}.`) : t("Deine Leitung geht das mit euch zusammen durch.", "Who leads you goes through it with you.")}</p></section>{/if}
          {#if id}
            <section class="card"><div class="acts"><button class="b l" onclick={() => print()}>{t("Drucken", "Print")}</button></div>
              {#if x.old?.length}<details><summary>{t("Frühere Fassungen", "Earlier versions")}</summary>{#each x.old as o (o.no)}<details class="old"><summary>{t(`Bis zur Fassung ${o.no + 1}, vom ${longDay(o.at.slice(0, 10))}`, `Until version ${o.no + 1}, from ${longDay(o.at.slice(0, 10))}`)}</summary>{#if o.words}<Prose text={o.words} />{:else if o.file}<a class="lk" href={fileURL(+o.file)} target="_blank" rel="noreferrer">{t("Datei öffnen", "Open the file")}</a>{/if}</details>{/each}</details>{/if}
            </section>
          {/if}
        </div>
      </div>
    {/key}
  {/if}
</div>

<style>
  .tall {
    height: 480px;
  }
  h1:focus {
    outline: none;
  }
  .sheetp {
    min-width: 0;
    padding: clamp(24px, 6cqi, 64px);
    border-radius: var(--r-card);
    background: light-dark(#fff, var(--surface));
    box-shadow: var(--shadow-lg);
    font-size: 1rem;
    line-height: 1.65;
    overflow-wrap: anywhere;
  }
  .side {
    position: sticky;
    top: 76px;
  }
  .side .says {
    margin: 8px 0 16px;
  }
  .done {
    display: flex;
    align-items: center;
    gap: 10px;
    font-weight: 500;
  }
  .done :global(svg) {
    color: var(--ok);
  }
  details {
    margin-top: 14px;
  }
  .sign {
    display: none;
  }
  @media (max-width: 67.5em) {
    .side {
      position: static;
    }
  }
  @media print {
    .side,
    .head .eyebrow {
      display: none;
    }
    .sheetp {
      padding: 0;
      box-shadow: none;
      background: none;
      color: #000;
      font-size: 11.5pt;
      line-height: 1.45;
    }
    .cols {
      display: block;
    }
    .sign {
      display: grid;
      gap: 34px;
      margin-top: 28px;
    }
    .sign p {
      display: grid;
      grid-template-columns: 2fr 1fr 2fr;
      gap: 20px;
      break-inside: avoid;
    }
    .sign span {
      padding-top: 4px;
      border-top: 1px solid #000;
      font-size: 9pt;
    }
  }
</style>
