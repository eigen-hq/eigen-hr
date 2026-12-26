<script lang="ts">
  // Something for others to read: a text the app has ready, one's own words,
  // or a file. Changing one that is there asks everyone again.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, fileURL, t, tell, upload, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { iso, longDay } from "../words.ts";
  let { me, id = "", start = "", there = [], text, onclose, ondone }: { me: Me; /** One that is there, to change. */ id?: string; /** The draft to begin with. */ start?: string; /** Drafts in use already. */ there?: string[]; /** Words that are there already. */ text?: { title: string; words: string }; onclose: () => void; ondone?: () => void } = $props();
  const hr = $derived(!!me.more.hr);
  const staff = data(() => api.listStaff({}), []);
  const here = $derived(staff.value?.people.filter((p) => p.stage === "here") ?? []);
  const drafts: [string, string, string][] = [
    ["house", t("Hausregeln", "House rules"), t("Handy, Pausen, Schlüssel: einmal gesagt, und niemand muss raten.", "Phones, breaks, keys: said once, and nobody has to guess.")],
    ["safety", t("Sicher arbeiten", "Working safely"), t("Die Unterweisung für eure Arbeit, einmal im Jahr.", "The briefing for your work, once a year.")],
    ["privacy", t("Was wir über dich speichern", "What we keep about you"), t("Der Datenschutzhinweis für alle, die hier arbeiten.", "The privacy notice for everyone who works here.")],
    ["equal", t("Wenn dich jemand schlecht behandelt", "If someone treats you badly"), t("An wen man sich wenden kann. Jede Firma muss es sagen.", "Who to turn to. Every company has to say it.")],
    ["report", t("Wenn dir etwas Unrechtes auffällt", "If you notice something wrong"), t("Ab fünfzig Leuten nötig, vorher freiwillig.", "Needed from fifty people on, before that by choice.")],
  ];
  let step = $state<"pick" | "write">("pick"), key = $state(""), title = $state(""), words = $state(""), file = $state<{ id: number; name: string }>();
  let held = $state(false), yearly = $state(0), to = $state<"all" | "teams" | "titles">("all"), some = $state.raw<string[]>([]), writing = $state(false), wish = $state(""), due = $state(""), was = "";
  const today = iso(new Date());
  const doing = new Doing();
  const open = (k: string) =>
    doing.do(async () => {
      if (k) {
        const d = await api.draftBriefing({ key: k });
        (title = d.title), (words = d.words), (held = d.held), (yearly = d.every ?? 0);
      } else writing = true;
      key = k;
      step = "write";
    }, true);
  // svelte-ignore state_referenced_locally
  if (id)
    void doing.do(async () => {
      const b = await api.getBriefing({ id });
      (key = b.key ?? ""), (title = b.title), (words = b.words ?? ""), (held = b.held), (yearly = b.every ?? 0);
      if (b.due && b.due >= today) due = was = b.due;
      if (b.file) file = { id: +b.file, name: b.title };
      if (b.aim.teams?.length) (to = "teams"), (some = b.aim.teams);
      else if (b.aim.titles?.length) (to = "titles"), (some = b.aim.titles);
      step = "write";
    }, true);
  else if (start) void open(start);
  // svelte-ignore state_referenced_locally
  else if (text) ({ title, words } = text), (step = "write");
  const fit = () => doing.do(async () => ((words = (await api.draftBriefing({ key, wish })).words), (wish = "")), true);
  const choices = $derived([...new Set(here.filter((p) => hr || p.lead === me.more.id).map((p) => (to === "teams" ? p.team : p.title)).filter(Boolean))].sort());
  const flip = (x: string) => (some = some.includes(x) ? some.filter((y) => y !== x) : [...some, x]);
  async function take(e: Event) {
    const box = e.currentTarget as HTMLInputElement, x = box.files?.[0];
    if (!x) return;
    await doing.do(async () => {
      file = { id: (await upload(x)).id, name: x.name };
      title ||= x.name.replace(/\.\w+$/, "");
      step = "write";
    }, true);
    box.value = "";
  }
  const give = () =>
    doing.do(async () => {
      // Teams that are left out of a text about food stay left out.
      const aim = to === "all" ? (id ? undefined : {}) : { [to]: some };
      await api.giveBriefing({ id: id || undefined, key: key || undefined, title, words, file: file?.id, held, every: yearly, aim, due: due || was ? due : undefined });
      const by = due && t(` Zeit ist bis ${longDay(due)}.`, ` There is time until ${longDay(due)}.`);
      tell((id ? t("Gespeichert. Hat sich der Text geändert, lesen ihn alle noch einmal.", "Saved. If the text changed, everyone reads it again.") : held ? t("Die Leitungen bekommen Bescheid.", "The leads hear of it.") : t("Alle finden es auf ihrer Startseite, und eine Mail kommt morgen früh.", "Everyone finds it on their start page, and a mail comes tomorrow morning.")) + by, { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={id ? t("Text ändern", "Change the text") : step === "pick" ? t("Etwas zum Lesen geben", "Give something to read") : title || t("Dein Text", "Your text")} wide={step === "write"} {onclose}>
  <div class="stack">
    {#if step === "pick"}
      {#if doing.now && (id || start)}<div class="wait tall"></div>
      {:else}
        <p class="says">{t("Alle bestätigen es nach dem Lesen selbst. Wer es vergisst, wird freundlich erinnert.", "Everyone confirms it with one press after reading. Whoever forgets gets a kind reminder.")}</p>
        <div class="rows">
          {#each drafts.filter(([k]) => !there.includes(k) && (hr || k === "house" || k === "safety")) as [k, name, why] (k)}<button class="row" disabled={doing.now} onclick={() => open(k)}><Icon name="files" size={16} /><span class="mid"><b>{name}</b><small>{why}</small></span><Icon name="arrow" size={13} /></button>{/each}
          <button class="row" onclick={() => open("")}><Icon name="write" size={16} /><span class="mid"><b>{t("Eigener Text", "Your own text")}</b><small>{t("Zum Beispiel, was sich nächste Woche ändert.", "Such as what changes next week.")}</small></span><Icon name="arrow" size={13} /></button>
          <label class="row up"><Icon name="clip" size={16} /><span class="mid"><b>{t("Eine Datei", "A file")}</b><small>{t("Ein PDF oder Dokument, das ihr schon habt.", "A PDF or document you already have.")}</small></span><Icon name="arrow" size={13} /><input type="file" class="vh" onchange={take} /></label>
        </div>
      {/if}
    {:else}
      {#if writing}
        <label class="field"><span>{t("Titel", "Title")}</span><input bind:value={title} data-first /></label>
        {#if !file}<label class="field"><span>{t("Text", "Text")}</span><textarea rows="12" bind:value={words}></textarea></label>{/if}
      {:else if words}
        <article><Prose text={words} /></article>
        <button class="b q" onclick={() => (writing = true)}><Icon name="write" size={14} />{t("Selbst ändern", "Change it yourself")}</button>
        {#if me.model && (key === "safety" || key === "house")}
          <form class="fit" onsubmit={(e) => (e.preventDefault(), wish.trim() && fit())}><label class="field"><span>{t("Was ist bei euch besonders?", "What is special at your place?")}</span><input bind:value={wish} placeholder={t("Im Hof fahren morgens Lieferwagen", "Vans drive through the yard in the morning")} /></label><button class="b" disabled={doing.now || !wish.trim()}>{doing.now ? t("Moment", "One moment") : t("Einarbeiten", "Work it in")}</button></form>
        {/if}
      {/if}
      {#if file}<div class="acts"><a class="chip" href={fileURL(file.id)} target="_blank" rel="noreferrer"><Icon name="clip" size={14} />{file.name}</a><label class="lk up">{t("Andere Datei nehmen", "Take another file")}<input type="file" class="vh" onchange={take} /></label></div>{#if !writing}<label class="field"><span>{t("Titel", "Title")}</span><input bind:value={title} /></label>{/if}{/if}
      <div class="field"><span>{t("Für wen?", "For whom?")}</span>
        <div><div class="seg" role="radiogroup" aria-label={t("Für wen?", "For whom?")}>
          <button role="radio" aria-checked={to === "all"} onclick={() => (to = "all")}>{hr ? t("Alle", "Everyone") : t("Mein Team", "My team")}</button>
          {#if hr}<button role="radio" aria-checked={to === "teams"} onclick={() => ((to = "teams"), (some = []))}>{t("Teams", "Teams")}</button>{/if}
          <button role="radio" aria-checked={to === "titles"} onclick={() => ((to = "titles"), (some = []))}>{t("Aufgaben", "Jobs")}</button>
        </div></div>
      </div>
      {#if to !== "all"}<div class="acts" role="group" aria-label={t("Wer genau?", "Who exactly?")}>{#each choices as x (x)}<button class="chip" aria-pressed={some.includes(x)} onclick={() => flip(x)}>{x}</button>{/each}</div>{/if}
      <label class="field"><span>{held ? t("Bis wann besprechen?", "Gone through by when?") : t("Bis wann lesen?", "Read by when?")}</span><input type="date" bind:value={due} min={today} /><small>{held ? t("Ohne Tag sind es vier Wochen. Neue hören es vor der ersten Arbeit.", "Without a day it is four weeks. Who is new hears it before the first work.") : t("Ohne Tag ist es eine Woche. Beginnt etwas Neues, nimm den Tag davor.", "Without a day it is a week. If something new begins, take the day before.")}</small></label>
      <label class="check"><input type="checkbox" checked={yearly > 0} onchange={(e) => (yearly = e.currentTarget.checked ? 12 : 0)} /><span>{yearly > 12 ? t(`Kommt alle ${yearly} Monate wieder`, `Comes back every ${yearly} months`) : t("Kommt jedes Jahr wieder", "Comes back every year")}</span></label>
      <label class="check"><input type="checkbox" bind:checked={held} /><span>{t("Die Leitung spricht es mit ihren Leuten durch", "The lead goes through it with their people")}</span></label>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if step === "write"}<button class="b p l" disabled={doing.now || !title.trim() || (!words.trim() && !file) || (to !== "all" && !some.length)} onclick={give}>{id ? t("Speichern", "Save") : held ? t("Den Leitungen geben", "Give it to the leads") : t("Zum Lesen geben", "Give it to read")}</button>{/if}
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .tall {
    height: 260px;
  }
  .row .mid {
    display: grid;
  }
  .row > :global(svg) {
    color: var(--t2);
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
  .up {
    cursor: pointer;
  }
  .up:focus-within {
    outline: 2px solid var(--focus);
  }
  article {
    max-height: 44vh;
    padding: 20px 22px;
    overflow-y: auto;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.55;
  }
  textarea {
    min-height: 220px !important;
  }
  .stack > .b {
    justify-self: start;
  }
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .fit {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: end;
    gap: 8px;
  }
  .fit .b {
    height: 40px;
  }
  @media (max-width: 45em) {
    .chip {
      min-height: 44px;
    }
  }
</style>
