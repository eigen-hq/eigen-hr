<script lang="ts">
  // One payslip, looked at before it is handed out: the page itself, what
  // does not fit on it, and the one step that helps.
  import { data, day, Doing, first, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Slip } from "../api.ts";
  import { monthName } from "../words.ts";
  import Sides from "./Sides.svelte";
  let { slip: s, stays, onkeep, onask, onclose, ondone }: { slip: Slip; stays: boolean; onkeep: () => void; onask: () => void; onclose: () => void; ondone: () => void } = $props();
  const doing = new Doing();
  const staff = data(async () => (s.person ? undefined : (await api.listStaff({})).people), []);
  // svelte-ignore state_referenced_locally
  let who = $state(s.guess ?? "");
  const place = () => doing.do(async () => (await api.placePayslip({ id: s.id, person: who }), ondone()), true);
  const drop = () => doing.do(async () => (await api.dropPayslip({ id: s.id }), tell(t("Herausgenommen.", "Taken out."), { undo: true }), onclose(), ondone()), true);
  const twice = $derived(s.doubts?.[0]?.kind === "twice"), odd = $derived(!!s.doubts?.length && !twice);
  const title = $derived(s.name ? `${s.name}, ${monthName(s.month)}` : t("Wem gehört das?", "Whose is this?"));
</script>

<Sheet {title} wide {onclose}>
  {#snippet lead()}{#if s.name}<Avatar name={s.name} size={28} />{/if}{/snippet}
  <div class="stack">
    {#if !s.person}
      <p class="says">{t("Name und Personalnummer darauf passen zu niemandem sicher. Sieh kurz nach, wem es gehört. Ist es keine Abrechnung, nimm es heraus.", "The name and staff number on it fit nobody for sure. Have a quick look whose it is. If it is no payslip, take it out.")}</p>
      <label class="field"><span>{t("Gehört", "Belongs to")}</span>
        <select bind:value={who}><option value="" disabled>{t("Bitte wählen", "Please choose")}</option>{#each staff.value ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    {/if}
    {#if s.person}{#each s.doubts ?? [] as d (d.words)}<p class="odd">{d.words}</p>{/each}{/if}
    {#if s.asked && odd}<p class="says">{t(`Danach hast du das Lohnbüro ${day(s.asked)} gefragt. Die neue ersetzt diese hier von selbst.`, `You asked the payroll office about it ${day(s.asked)}. The new one replaces this one by itself.`)}</p>{/if}
    {#if s.hint}<p class="says">{s.hint}</p>{/if}
    {#if s.given}<p class="says">{t(`Ausgeteilt ${day(s.given)}${s.by ? ` von ${s.by}` : ""}.`, `Handed out ${day(s.given)}${s.by ? ` by ${s.by}` : ""}.`)}{#if s.print}{" "}{t(`${first(s.name ?? "")} hat hier kein Konto und bekommt sie auf Papier.`, `${first(s.name ?? "")} has no account here and gets it on paper.`)}{/if}</p>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    <Sides id={s.id} pages={s.pages} label={title} />
  </div>
  {#snippet foot()}
    {#if s.given}<a class="b l" href="/api/files/{s.file}" target="_blank" rel="noreferrer">{t("PDF öffnen", "Open the PDF")}</a>
    {:else if !s.person}
      <button class="b p l" disabled={doing.now || !who} onclick={place}>{who ? t(`Gehört ${staff.value?.find((p) => p.id === who)?.name ?? ""}`, `It is ${staff.value?.find((p) => p.id === who)?.name ?? ""}'s`) : t("Zuordnen", "Assign")}</button>
      <button class="b l" disabled={doing.now} onclick={drop}>{t("Keine Abrechnung", "No payslip")}</button>
    {:else if twice}<button class="b p l" disabled={doing.now} onclick={drop}>{t("Diese herausnehmen", "Take this one out")}</button>
    {:else}
      {#if odd}<button class="b l" class:p={!s.asked} onclick={onask}>{s.asked ? t("Noch einmal fragen", "Ask again") : t("Beim Lohnbüro nachfragen", "Ask the payroll office")}</button>{/if}
      <button class="b l" onclick={onkeep}>{stays ? (odd ? t("Trotzdem austeilen", "Hand it out anyway") : t("Doch mit austeilen", "Hand it out after all")) : t("Hierbehalten", "Hold it back")}</button>
    {/if}
    <button class="b q l" onclick={onclose}>{t("Schließen", "Close")}</button>
  {/snippet}
</Sheet>

<style>
  .odd {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.35;
    text-wrap: balance;
  }
</style>
