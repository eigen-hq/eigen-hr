<script lang="ts">
  // "We are having a child", told in one sentence, and what changed about it.
  // The reason to come here again may be a sad one, so that way is here too,
  // quietly. Before anything is told, one sees in peace what would hold.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Kid } from "../../api.ts";
  import { add, iso } from "../../words.ts";
  import Road from "./Road.svelte";
  let { person, name = "", child, lead = "", open, onclose, ondone }: { person?: string; /** Empty: about oneself. */ name?: string; child?: Kid; lead?: string; open: (what: "born" | "lost") => void; onclose: () => void; ondone: () => void } = $props();
  const today = iso(new Date());
  // svelte-ignore state_referenced_locally
  let role = $state(child?.role ?? "mother"), due = $state(child?.due ?? ""), knows = $state(false), works = $state(child?.worksTo ?? "");
  const doing = new Doing(), looking = new Doing();
  /** What would hold, for one's own eyes: nothing of it is kept. */
  let see = $state.raw<Awaited<ReturnType<typeof api.lookAtChild>>>(), n = 0;
  $effect(() => {
    const ask = { due, role };
    if (child || name || !due) return void (see = undefined);
    const mine = ++n;
    const wait = setTimeout(() => api.lookAtChild(ask).then(
      (v) => mine === n && ((see = v), (looking.fault = undefined)),
      (e) => mine === n && ((see = undefined), (looking.fault = e)),
    ), 150);
    return () => clearTimeout(wait);
  });
  const save = () =>
    doing.do(async () => {
      const x = await api.tellChild({ person, role: child ? undefined : role, due, leadKnows: knows || undefined, worksTo: child && works !== (child.worksTo ?? "") ? works : undefined });
      if (child) tell(x.says || t("Alles ist auf den neuen Stand gebracht.", "Everything follows the new dates."), { undo: true });
      else if (name) tell(t("Eingetragen. Was jetzt dran ist, steht unter Heute.", "Entered. What is up now stands under Today."), { undo: true });
      else tell(x.role === "mother" ? t("Herzlichen Glückwunsch. Um den Papierkram kümmern wir uns.", "Congratulations. We see to the paperwork.") : t("Herzlichen Glückwunsch euch beiden.", "Congratulations to you both."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={child ? t("Was hat sich geändert?", "What has changed?") : name ? t(`${name} bekommt ein Kind`, `${name} is having a child`) : t("Ein Kind kommt. Wie schön.", "A child is coming. How lovely.")} {onclose}>
  <div class="stack">
    {#if !child}
      <div class="seg" role="radiogroup" aria-label={t("Wer bekommt das Kind?", "Who is having the child?")}>
        <button type="button" role="radio" aria-checked={role === "mother"} onclick={() => (role = "mother")}>{name ? t(`${name} ist schwanger`, `${name} is pregnant`) : t("Ich bin schwanger", "I am pregnant")}</button>
        <button type="button" role="radio" aria-checked={role === "parent"} onclick={() => (role = "parent")}>{name ? t("Die Partnerin", "The partner is") : t("Meine Partnerin", "My partner is")}</button>
      </div>
    {/if}
    {#if !child?.born}<label class="field"><span>{t("Errechneter Termin", "Expected day")}</span><input type="date" bind:value={due} min={add(today, -21)} max={add(today, 290)} required data-first /></label>{/if}
    {#if child?.role === "mother" && child.rests && !child.born}
      <label class="field"><span>{name ? t(`Letzter Arbeitstag, nur wenn ${name} selbst länger arbeiten möchte`, `Last day of work, only if ${name} wants to work longer`) : t("Letzter Arbeitstag, nur wenn du selbst länger arbeiten möchtest", "Last day of work, only if you want to work longer")}</span><input type="date" bind:value={works} min={add(child.rests.from, -1)} max={add(due, -1)} /></label>
    {/if}
    {#if !child && !name}
      <div class="see" aria-live="polite">
        {#if looking.fault}<Fault fault={looking.fault} small />
        {:else if see}
          <Road child={{ due, role, rests: see.rests } as Kid} />
          <ul class="says">{#each see.says as s (s)}<li>{s}</li>{/each}</ul>
        {:else}<p class="mute">{t("Gib den Termin ein, dann siehst du in Ruhe, was für dich gilt. Gespeichert wird erst etwas, wenn du es erzählst.", "Enter the day and see in peace what holds for you. Nothing is kept until you tell it.")}</p>{/if}
      </div>
    {/if}
    {#if !child && (name || see)}
      {#if lead && !name}
        <div class="field">
          <span>{t(`Soll ${lead} es auch wissen?`, `Should ${lead} know too?`)}</span>
          <div class="seg" role="radiogroup" aria-label={t(`Soll ${lead} es auch wissen?`, `Should ${lead} know too?`)}>
            <button type="button" role="radio" aria-checked={!knows} onclick={() => (knows = false)}>{t("Noch nicht", "Not yet")}</button>
            <button type="button" role="radio" aria-checked={knows} onclick={() => (knows = true)}>{t(`Ja, sag es ${lead}`, `Yes, tell ${lead}`)}</button>
          </div>
        </div>
      {/if}
      <p class="says small">{name ? t(`Trag es nur ein, wenn ${name} es dir selbst gesagt hat. Außer dir erfährt es niemand.`, `Enter it only if ${name} told you. Nobody hears of it but you.`) : role === "mother" ? t("Erzählst du es, gilt das: Wer sich hier um Personal kümmert, erfährt es, damit du gleich geschützt bist. Sonst niemand. Kollegen sehen später nur, dass du nicht da bist.", "If you tell it: who looks after people here hears of it, so that you are protected at once. Nobody else does. Colleagues later only see that you are away.") : t("Erzählst du es, gilt das: Wer sich hier um Personal kümmert, erfährt es, sonst niemand. Kollegen sehen später nur, dass du nicht da bist.", "If you tell it: who looks after people here hears of it, nobody else does. Colleagues later only see that you are away.")}</p>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {#if child}
      <div class="more" class:only={child.born}>
        {#if !child.born}<button type="button" class="b" onclick={() => open("born")}>{t("Das Kind ist schon da", "The child is here already")}</button>
        {:else}<button type="button" class="b" onclick={() => open("born")}>{t("Geburtstag oder längerer Schutz", "Birthday or longer protection")}</button>{/if}
        <button type="button" class="b q" onclick={() => open("lost")}>{name ? t(`${name} hat das Kind verloren`, `${name} has lost the child`) : t("Ich habe mein Kind verloren", "I have lost my child")}</button>
      </div>
    {/if}
  </div>
  {#snippet foot()}
    {#if !child?.born}<button class="b p l" disabled={!due || doing.now} onclick={save}>{child ? t("Speichern", "Save") : name ? t("Eintragen", "Enter it") : t("Erzählen", "Tell")}</button>{/if}
    <button class="b q l" onclick={onclose}>{see ? t("Noch für mich behalten", "Keep it to myself for now") : t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .see,
  .see ul {
    display: grid;
    gap: 10px;
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    padding-top: 14px;
    border-top: 1px solid var(--field);
  }
  .only {
    padding-top: 0;
    border: 0;
  }
</style>
