<script lang="ts">
  // The record put right: only what was changed is sent.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type AccidentPaper } from "../../api.ts";
  import { field, iso, minutes } from "../../words.ts";
  let { a, all, onclose, ondone }: { a: AccidentPaper; /** Their own, or for who looks after people: a lead is told of no doctor. */ all: boolean; onclose: () => void; ondone: (p: AccidentPaper) => void } = $props();
  // svelte-ignore state_referenced_locally
  const was = { outsider: a.outside ? a.name : "", firm: a.firm === "none" ? "" : (a.firm ?? ""), what: a.what ?? "", day: a.day, at: a.minute == null ? "" : field(a.minute), way: !!a.way, place: a.place ?? "", injury: a.injury ?? "", aid: a.aid ?? "", witness: a.witness ?? "", doctor: a.doctor ?? "" };
  let v = $state({ ...was });
  // svelte-ignore state_referenced_locally
  const out = !!a.outside;
  const lines = [
    ["place", t("Wo", "Where")],
    ["injury", t("Was ist verletzt, und wie", "What is hurt, and how")],
    ["aid", t("Wer hat geholfen, und wie", "Who helped, and how")],
    ["witness", t("Wer hat es gesehen", "Who saw it")],
    ["doctor", t("Zuerst behandelt von", "First treated by")],
  ] as const;
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const text = Object.fromEntries((["outsider", "firm", "what", "place", "injury", "aid", "witness", "doctor"] as const).filter((k) => v[k] !== was[k]).map((k) => [k, v[k]]));
      ondone(await api.noteAccident({ id: a.id, ...text, day: v.day !== was.day ? v.day : undefined, way: v.way !== was.way ? v.way : undefined, minute: v.at !== was.at && v.at ? minutes(v.at) : undefined }));
      tell(t("Geändert.", "Changed."), { undo: true });
      onclose();
    }, true);
</script>

<Sheet title={t("Den Eintrag ändern", "Change the entry")} {onclose}>
  <form class="stack" id="fix" onsubmit={(e) => (e.preventDefault(), save())}>
    <label class="field"><span>{t("Was passiert ist", "What happened")}</span><textarea bind:value={v.what} rows="3" maxlength="4000" required></textarea></label>
    {#if out}
      <div class="pair">
        <label class="field"><span>{t("Name", "Name")}</span><input bind:value={v.outsider} maxlength="200" required autocomplete="off" /></label>
        <label class="field"><span>{t("Firma", "Company")}</span><input bind:value={v.firm} maxlength="200" autocomplete="off" /></label>
      </div>
    {/if}
    <div class="pair">
      <label class="field"><span>{t("Tag", "Day")}</span><input type="date" bind:value={v.day} max={iso(new Date())} required /></label>
      <label class="field"><span>{t("Uhrzeit", "Time")}</span><input type="time" bind:value={v.at} /></label>
    </div>
    {#if !out}<label class="check"><input type="checkbox" bind:checked={v.way} /><span>{t("Es war auf dem Arbeitsweg", "It was on the way to or from work")}</span></label>{/if}
    {#each lines.filter(([k]) => all || k !== "doctor") as [k, label] (k)}<label class="field"><span>{label}</span><input bind:value={v[k]} maxlength="600" autocomplete="off" /></label>{/each}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="fix" disabled={doing.now}>{t("Ändern", "Change")}</button>
    <button class="b q l" onclick={onclose}>{t("Zurück", "Back")}</button>
  {/snippet}
</Sheet>
