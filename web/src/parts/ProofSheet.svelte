<script lang="ts">
  // One proof: a photo or a file, what stands on it is read, the person looks
  // and says yes. Where nothing could be read, two fields.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, fileURL, first, t, tell, upload } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Mate } from "../api.ts";
  import { iso } from "../words.ts";
  let { person = "", name = "", mine = false, kind = "", title: called = "", people = [], onclose, ondone }: { person?: string; name?: string; mine?: boolean; /** What it is, if that is known. */ kind?: string; title?: string; /** To choose from, when it is not said whose it is. */ people?: Mate[]; onclose: () => void; ondone?: () => void } = $props();
  const kinds: [string, string][] = [
    ["hygiene", t("Bescheinigung vom Gesundheitsamt", "Certificate from the health office")], ["firstaid", t("Erste Hilfe", "First aid")], ["licence", t("Führerschein, im Original gesehen", "Driving licence, original seen")], ["forklift", t("Staplerschein", "Forklift licence")],
    ["driver", t("Schlüsselzahl 95", "Code 95")], ["right", t("Erlaubnis zu arbeiten", "Permission to work")], ["measles", t("Masernschutz", "Measles protection")], ["youth", t("Untersuchung für junge Leute", "Check-up for young people")], ["training", t("Fortbildung", "Training")], ["own", t("Etwas anderes", "Something else")],
  ];
  // svelte-ignore state_referenced_locally
  let who = $state(person), what = $state(kind || "own"), title = $state(called);
  let file = $state<number>(), shot = $state(""), issued = $state(""), until = $state(""), notes = $state.raw<string[]>([]), step = $state<"pick" | "read" | "look">("pick"), eye = $state(false), unread = $state(false);
  const doing = new Doing();
  const free = $derived(what === "own" || what === "training");
  const seen = $derived(what === "licence");
  // The program works these out from the day on the paper.
  const counted = $derived(["firstaid", "driver", "youth", "hygiene", "measles"].includes(what));
  async function take(e: Event) {
    const box = e.currentTarget as HTMLInputElement, x = box.files?.[0];
    if (!x) return;
    step = "read";
    await doing.do(async () => {
      file = (await upload(x)).id;
      shot = x.type.startsWith("image/") ? fileURL(file) : "";
      const r = await api.readProof({ file, person: who || undefined, kind: kind || undefined });
      if (r.kind && !kind) what = r.kind;
      title ||= r.title ?? "";
      issued = r.issued ?? "";
      until = r.until ?? "";
      notes = r.notes;
      eye = !!r.byEye;
      unread = !!r.unread;
    }, true);
    step = file ? "look" : "pick";
    box.value = "";
  }
  const keep = () =>
    doing.do(async () => {
      await api.keepProof({ person: who || undefined, kind: what, title: free ? title : undefined, issued: issued || undefined, until: until && !["firstaid", "driver", "youth"].includes(what) ? until : undefined, file });
      tell(mine ? t("Danke. Ich sage dir rechtzeitig Bescheid, wenn es wieder so weit ist.", "Thank you. I tell you in time when it is due again.") : t("Eingetragen.", "Entered."), { undo: true });
      ondone?.();
      onclose();
    }, true);
  const today = iso(new Date());
  const head = $derived(called || kinds.find(([k]) => k === kind)?.[1] || (mine ? t("Einen Nachweis zeigen", "Show a proof") : name ? t(`Ein Nachweis von ${first(name)}`, `A proof from ${first(name)}`) : t("Einen Nachweis eintragen", "Enter a proof")));
</script>

<Sheet title={head} {onclose}>
  <div class="stack">
    {#if !person}<label class="field"><span>{t("Von wem?", "Whose is it?")}</span><select bind:value={who}><option value="" disabled>{t("Bitte wählen", "Please choose")}</option>{#each people as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    {:else if !mine}<p class="who"><Avatar {name} size={32} /><b>{name}</b></p>{/if}

    {#if step === "pick" && !seen}
      {#if mine && kind === "right"}<p class="says">{t("Die Verlängerung beantragst du vor dem letzten Tag. Dann gilt die alte Erlaubnis weiter, bis das Amt entschieden hat, und ein Foto der Bescheinigung darüber reicht hier. Brauchst du dafür etwas von uns, sag Bescheid.", "Apply for the extension before the last day. Then the old permit goes on until the office has decided, and a photo of the paper about it is enough here. If you need anything from us for it, say so.")}</p>{/if}
      <label class="drop" class:off={!who && !mine}>
        <Icon name="clip" size={22} />
        <b>{t("Foto machen oder Datei wählen", "Take a photo or choose a file")}</b>
        <small>{t("Name und Daten lese ich ab, du schaust nur kurz drüber.", "I read the name and the days off it, you only have a quick look.")}</small>
        <input type="file" class="vh" accept="image/*,application/pdf,.docx,.odt,.txt" disabled={!who && !mine} onchange={take} />
      </label>
      {#if !kind}<p class="says small">{t("Führerschein, Kurs, Bescheinigung: Was es ist, erkenne ich meist selbst.", "Licence, course, certificate: I usually see for myself what it is.")}</p>{/if}
      <button class="b q" onclick={() => (step = "look")}>{t("Ohne Foto eintragen", "Enter it without a photo")}</button>
    {:else if step === "read"}
      <div class="reading" role="status"><div class="wait pic"></div><p class="t-title">{t("Ich lese kurz", "Reading it")}</p><p class="says">{t("Das dauert ein paar Sekunden.", "It takes a few seconds.")}</p></div>
    {:else}
      {#if shot}<a class="shot" href={shot} target="_blank" rel="noreferrer"><img src={shot} alt={t("Dein Foto", "Your photo")} /></a>{/if}
      {#if file}<p class="says">{unread ? t("Ablesen konnte ich es nicht. Trag bitte kurz ein, was darauf steht.", "I could not read it. Please enter what is on it.") : eye ? t("Das habe ich vom Foto abgelesen. Stimmt es?", "I read this off the photo. Is it right?") : t("Das steht darauf. Stimmt es?", "This is what it says. Is it right?")}</p>{/if}
      {#each notes as n, i (i)}<p class="note"><Icon name="info" size={15} /><span>{n}</span></p>{/each}
      {#if !kind}<label class="field"><span>{t("Was ist es?", "What is it?")}</span><select bind:value={what}>{#each kinds.filter(([k]) => !mine || k !== "licence") as [k, w] (k)}<option value={k}>{w}</option>{/each}</select></label>{/if}
      {#if free}<label class="field"><span>{t("Wie heißt es?", "What is it called?")}</span><input bind:value={title} placeholder={t("zum Beispiel Kranschein", "such as crane licence")} /></label>{/if}
      <div class="pair">
        <label class="field"><span>{seen ? t("Gesehen am", "Seen on") : t("Ausgestellt am", "Issued on")}</span><input type="date" bind:value={issued} max={today} /></label>
        {#if !counted && !seen}<label class="field"><span>{t("Gilt bis, wenn es darauf steht", "Holds until, if it says so")}</span><input type="date" bind:value={until} /></label>{/if}
      </div>
      {#if what === "firstaid"}<p class="says small">{t("Der Kurs gilt zwei Jahre. Acht Wochen vorher melde ich mich.", "The course holds for two years. I get in touch eight weeks before.")}</p>
      {:else if what === "driver"}<p class="says small">{t("Das gilt fünf Jahre. Ein halbes Jahr vorher melde ich mich.", "It holds for five years. I get in touch half a year before.")}</p>
      {:else if what === "hygiene"}<p class="says small">{t("Das Blatt läuft nicht ab, einmal genügt.", "The sheet does not run out, once is enough.")}</p>
      {:else if what === "right"}<p class="says small">{mine ? t("Das siehst nur du und wer sich um Personal kümmert.", "Only you and who looks after people see this.") : t("Das sieht sonst nur der Mensch selbst, auch nicht die Leitung.", "Only the person sees this besides you, not even their lead.")}</p>{/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if step === "look" || seen}<button class="b p l" disabled={doing.now || (!who && !mine) || (free && !title.trim())} onclick={keep}>{file && !unread ? t("Stimmt, eintragen", "That is right") : seen ? t("Gesehen, ist gültig", "Seen, it is valid") : t("Eintragen", "Enter it")}</button>{/if}
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .who {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .drop {
    display: grid;
    justify-items: center;
    gap: 6px;
    padding: 32px 20px;
    border-radius: var(--r-md);
    background: var(--field);
    text-align: center;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .drop:hover {
    background: var(--tint2);
  }
  .drop:focus-within {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .off {
    opacity: 0.5;
    cursor: default;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .stack > .b {
    justify-self: start;
  }
  .reading {
    display: grid;
    justify-items: center;
    gap: 6px;
    padding: 12px 0 20px;
    text-align: center;
  }
  .pic {
    width: 100%;
    height: 150px;
    margin-bottom: 12px;
  }
  .shot img {
    display: block;
    max-width: 100%;
    max-height: 220px;
    margin: 0 auto;
    border-radius: var(--r-md);
  }
  .note {
    display: flex;
    gap: 10px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.45;
  }
  .note :global(svg) {
    margin-top: 3px;
  }
</style>
