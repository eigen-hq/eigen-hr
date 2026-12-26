<script lang="ts">
  // Asking for time off: say the days in a sentence or pick them, and see at
  // once what comes of it, who is away then, and which days close by would be
  // easier.
  import { data, Doing, first as firstName, here, t, talk } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type LeaveLook } from "../api.ts";
  import { told } from "../back.ts";
  import { add, days, holiday, iso, kinds, occasion, span } from "../words.ts";
  import CoursePaper from "./CoursePaper.svelte";
  import Pick from "./Pick.svelte";
  let { person, me, name = "", from = "", to = "", kind: k = "leave", onclose, ondone }: { person?: string; /** Whose wish it is. */ me: string; name?: string; from?: string; to?: string; kind?: string; onclose: () => void; ondone?: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let kind = $state(k), first = $state(from), last = $state(to), half = $state(false), part = $state("morning"), what = $state(""), note = $state(""), course = $state(""), file = $state<number>(), approved = $state(false);
  const rules = data(() => api.getRules({}), ["settings"]);
  const gifts = $derived(rules.value?.settings.special ?? []);
  let range = $state.raw<[string, string]>();
  const off = data(async () => (range ? api.listAway({ from: range[0], to: range[1] }) : undefined), ["absences"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const team = $derived(staff.value?.people.find((p) => p.id === me)?.team);
  const marks = $derived.by(() => {
    const out: Record<string, { free?: string; own?: boolean; who?: string[] }> = {};
    const at = (d: string) => (out[d] ??= {});
    for (const h of off.value?.holidays ?? []) at(h.day).free = holiday(h.name);
    const by = new Map(staff.value?.people.map((p) => [p.id, p])), seen = new Set<string>();
    // Away for two reasons on one day is away once.
    const there = (d: string, who: string) => seen.has(d + who) || !seen.add(d + who);
    for (const a of off.value?.away ?? []) {
      const p = by.get(a.person);
      if (a.person !== me && (!p || !team || p.team !== team)) continue;
      for (let d = a.first < range![0] ? range![0] : a.first; d <= a.last && d <= range![1]; d = add(d, 1)) a.person === me ? (at(d).own = true) : there(d, a.person) || (at(d).who ??= []).push(firstName(p!.name));
    }
    return out;
  });
  const end = $derived(last || first);
  const wish = $derived({ person, kind, first, last: end, half: half && first === end, part: half && first === end ? part : undefined, occasion: kind === "special" ? what || undefined : undefined, file: kind === "education" ? file : undefined, approved: (kind === "cure" && approved) || undefined });
  let seen = $state.raw<LeaveLook>(), n = 0;
  const looking = new Doing(), doing = new Doing();
  $effect(() => {
    const ask = wish;
    if (!first) return void (seen = undefined);
    const mine = ++n;
    const wait = setTimeout(async () => {
      looking.fault = undefined;
      try {
        const v = await api.lookAtLeave(ask);
        if (mine === n) (seen = v), (looking.fault = undefined);
      } catch (e) {
        if (mine === n) (seen = undefined), (looking.fault = e as typeof looking.fault);
      }
    }, 120);
    return () => clearTimeout(wait);
  });
  const clear = $derived(!!seen && !seen.snags.length);
  // In a sentence: a rule reads the days while one types, and the calendar
  // follows. What it does not understand goes to the assistant.
  let line = $state(""), took = $state.raw<LeaveLook["took"]>(), lost = $state(""), told1 = 0, yes = $state<HTMLButtonElement>();
  const coarse = matchMedia("(pointer: coarse)").matches; // there the keyboard would hide the calendar
  const read = async () => {
    const words = line.trim(), mine = ++told1;
    lost = "";
    if (!words) return false;
    try {
      const v = await api.lookAtLeave({ person, kind, words });
      if (mine !== told1 || !v.took) return false;
      took = v.took;
      ({ kind, first, last } = v.took);
      half = !!v.took.half;
      part = v.took.part || part;
      return true;
    } catch (e) {
      if (mine === told1) lost = [(e as Error).message, (e as { next?: string }).next].filter(Boolean).join(" ");
      return false;
    }
  };
  let typing: ReturnType<typeof setTimeout>;
  const typed = () => (clearTimeout(typing), (lost = ""), (typing = setTimeout(async () => (await read()) || (lost = ""), 300)));
  async function enter() {
    clearTimeout(typing);
    if (!line.trim()) return;
    if (await read()) return void setTimeout(() => yes?.focus(), 60);
    if (!here.me?.model) return;
    onclose();
    void talk.say(person ? t(`${firstName(name)} möchte frei haben: ${line.trim()}`, `${firstName(name)} would like time off: ${line.trim()}`) : t(`Ich möchte frei haben: ${line.trim()}`, `I would like time off: ${line.trim()}`), person ? { ref: `person/${person}` } : {});
  }
  // Whoever goes on by hand does not mean the sentence any more.
  $effect(() => {
    if (took && (took.first !== first || took.last !== last)) (took = undefined), (line = "");
  });
  const save = () =>
    doing.do(async () => {
      const a = await api.askLeave({ ...wish, note: note.trim() || undefined, course: kind === "education" ? course.trim() || undefined : undefined });
      told(kind === "cure" ? t("Eingetragen. Gute Erholung.", "Entered. Get well rested.") : a.state === "yes" ? t("Steht. Schöne freie Tage!", "Done. Enjoy the time off!") : t("Gefragt. Ich melde mich, sobald es eine Antwort gibt.", "Asked. I will tell you as soon as there is an answer."), () => api.cancelAbsence({ id: a.id }));
      ondone?.();
      onclose();
    }, true);
  // Only where the state gives days for a course, and by the name it has there.
  const study = $derived(rules.value?.study ?? "");
  const others = $derived(Object.entries(kinds).filter(([x]) => !["leave", "sick", "child", "parental", "maternity", "care", "rest"].includes(x) && (x !== "education" || study) && (x !== "cure" || !person || here.me?.more.hr))); // who leads them reads nothing of a cure
</script>

<Sheet title={person ? t(`Freie Tage für ${firstName(name)}`, `Time off for ${firstName(name)}`) : t("Wann möchtest du frei haben?", "When would you like time off?")} {onclose}>
  <div class="stack">
    <div>
      <input class="in" bind:value={line} oninput={typed} onkeydown={(e) => e.key === "Enter" && !e.isComposing && (e.preventDefault(), void enter())} placeholder={t("Sag es in einem Satz: eine Woche im März", "Say it in a sentence: a week in March")} aria-label={t("Wann, in einem Satz", "When, in a sentence")} autocomplete="off" enterkeyhint="go" data-first={coarse ? undefined : ""} />
      <p class="says small lost" role="status">{lost}</p>
    </div>
    <div class="top">
      <div class="seg" role="radiogroup" aria-label={t("Art", "Kind")}>
        <button type="button" role="radio" aria-checked={kind === "leave"} onclick={() => (kind = "leave")}>{t("Urlaub", "Leave")}</button>
        <button type="button" role="radio" aria-checked={kind === "comp"} onclick={() => (kind = "comp")}>{t("Überstunden", "Time in lieu")}</button>
        <button type="button" role="radio" aria-checked={kind !== "leave" && kind !== "comp"} onclick={() => (kind = "special")}>{t("Anderes", "Other")}</button>
      </div>
      {#if kind !== "leave" && kind !== "comp"}
        <select class="in" bind:value={kind} aria-label={t("Was ist der Anlass?", "What is it for?")}>{#each others.filter(([x]) => x !== "comp") as [x, w] (x)}<option value={x}>{t(x === "education" ? study : w.de, w.en)}</option>{/each}</select>
      {/if}
    </div>
    {#if kind === "special" && gifts.length}
      <div class="acts" role="radiogroup" aria-label={t("Was ist der Anlass?", "What is it for?")}>{#each gifts as g (g.id)}<button type="button" class="chip" role="radio" aria-checked={what === g.id} class:on={what === g.id} onclick={() => (what = what === g.id ? "" : g.id)}>{occasion(g)}</button>{/each}</div>
    {/if}
    <Pick bind:first bind:last min={person ? "" : iso(new Date())} {marks} onmonth={(a, b) => (range = [a, b])} />
    <div class="out" aria-live="polite">
      {#if looking.fault}<Fault fault={looking.fault} small />
      {:else if !first}<p class="mute">{t("Tipp den ersten und den letzten Tag an. Punkte zeigen, wer aus dem Team weg ist.", "Press the first and the last day. Dots show who of the team is away.")}</p>
      {:else if seen}
        {#if took?.best}<p class="says small">{seen.snags.length ? t("Ganz frei geht es in dem Monat nicht. So steht am wenigsten im Weg:", "No days in that month are quite clear. These have the least in the way:") : t("Die ersten Tage in dem Monat, gegen die nichts spricht:", "The first days in that month that nothing speaks against:")}</p>{/if}
        <p class="t-title cap">{span(first, end)}: {seen.days ? days(seen.days) : t("Kostet nichts", "Costs nothing")}{#if seen.left != null && seen.days}<span class="t2">, {seen.left >= 0 ? seen.year ? t(`danach bleiben für ${seen.year} noch ${days(seen.left)}`, `${days(seen.left)} left for ${seen.year} after`) : t(`danach bleiben ${days(seen.left)}`, `${days(seen.left)} left after`) : t("mehr, als übrig ist", "more than is left")}</span>{:else if seen.study}<span class="t2">, {t("kein Tag Urlaub weg", "no leave spent")}</span>{/if}</p>
        {#if seen.from && seen.days}<p class="says small">{seen.from}</p>{/if}
        {#if seen.study}
          <p class="says">{seen.study.says} {seen.snags.filter((s) => s.code === "team").map((s) => s.says).join(" ")}</p>
          <CoursePaper bind:file bind:title={course} />
          <input class="in" bind:value={course} placeholder={t("Wie heißt der Kurs?", "What is the course called?")} aria-label={t("Wie heißt der Kurs?", "What is the course called?")} />
        {:else if kind === "cure"}<p class="says">{seen.says}</p>
          <label class="check"><input type="checkbox" bind:checked={approved} /><span>{person ? t("Ich habe die Bewilligung gesehen", "I have seen the approval") : t("Ich habe die Bewilligung", "I have the approval")}</span></label>
        {:else if clear && seen.gives}<p class="says">{t(`Dafür gibt es bei euch ${days(seen.gives)}. Es steht fest, sobald du ja sagst.`, `You get ${days(seen.gives)} for this here. It is settled once you say yes.`)}</p>
        {:else if clear}<p class="says">{seen.says} {t("Passt für alle. Sobald du ja sagst, steht es fest.", "Fine for everyone. Once you say yes, it is settled.")}</p>
        {:else if seen.gives}<p class="says">{t(`Dafür gibt es bei euch ${days(seen.gives)}. Über mehr entscheidet ${seen.answers || "ein Mensch"}.`, `You get ${days(seen.gives)} for this here. ${seen.answers || "A person"} decides on more.`)}</p>
        {:else}<p class="says">{seen.says} {seen.snags.filter((s) => s.code !== "few-hours" && s.code !== "ask" || s.code === "ask" && seen!.snags.length === 1).map((s) => s.says).join(" ")} {seen.answers ? t(`${seen.answers} entscheidet darüber.`, `${seen.answers} decides on it.`) : t("Dann entscheidet ein Mensch.", "A person decides then.")}</p>{/if}
        {#if seen.behind?.length}<p class="says small">{seen.behind.join(" ")}</p>{/if}
        {#if seen.better?.length}
          <div class="acts"><span class="small t2">{t("Ginge sofort:", "Possible right away:")}</span>{#each seen.better as b (b.from)}<button type="button" class="chip" onclick={() => ((first = b.from), (last = b.to))}>{span(b.from, b.to)}</button>{/each}</div>
        {/if}
        {#if first === end && !seen.study && kind !== "cure"}<label class="check"><input type="checkbox" bind:checked={half} /><span>{t("Nur den halben Tag", "Only half the day")}</span></label>
          {#if half}<div class="seg" role="radiogroup" aria-label={t("Welche Hälfte?", "Which half?")}><button type="button" role="radio" aria-checked={part === "morning"} onclick={() => (part = "morning")}>{t("Vormittag frei", "Morning off")}</button><button type="button" role="radio" aria-checked={part === "afternoon"} onclick={() => (part = "afternoon")}>{t("Nachmittag frei", "Afternoon off")}</button></div>{/if}
        {/if}
        {#if !clear && !seen.study}<input class="in" bind:value={note} placeholder={t("Warum gerade dann? Hilft bei der Entscheidung.", "Why just then? It helps with the decision.")} aria-label={t("Warum gerade dann?", "Why just then?")} />{/if}
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  </div>
  {#snippet foot()}
    <button class="b p l" bind:this={yes} disabled={!seen || doing.now || (kind === "cure" && !approved)} onclick={save}>{clear || !seen ? (kind === "leave" ? t("Urlaub nehmen", "Take the leave") : t("Eintragen", "Enter it")) : seen.study?.right ? t("Fragen", "Ask") : t("Trotzdem fragen", "Ask anyway")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .lost {
    min-height: 1.5em;
  }
  .cap::first-letter {
    text-transform: uppercase;
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .top select {
    flex: 1 1 10rem;
    width: auto;
    min-height: 36px;
    padding: 6px 12px;
  }
  .out {
    display: grid;
    gap: 10px;
    min-height: 88px;
    align-content: start;
  }
</style>
