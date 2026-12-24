<script lang="ts">
  // A job to fill, as its ad will read.
  import { data, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Job } from "../api.ts";
  let { job, onclose, ondone }: { job?: Job; onclose: () => void; ondone: (j: Job) => void } = $props();
  // svelte-ignore state_referenced_locally
  let v = $state({ title: job?.title ?? "", words: job?.words ?? "", needs: (job?.needs ?? []).join("\n"), place: job?.place ?? "", hours: job?.hours ?? "", pay: job?.pay ?? "", team: job?.team ?? "", lead: job?.lead ?? "" });
  const staff = data(() => api.listStaff({}), ["people"]);
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const j = await api.keepJob({ ...v, id: job?.id, needs: v.needs.split("\n").map((x) => x.replace(/^[-•]\s*/, "").trim()).filter(Boolean), lead: v.lead || undefined });
      tell(t("Gespeichert.", "Saved."), { undo: true });
      onclose();
      ondone(j);
    }, true);
</script>

<Sheet wide title={job ? t("Stelle ändern", "Change the job") : t("Neue Stelle", "New job")} {onclose}>
  <form class="stack" id="job" onsubmit={(e) => (e.preventDefault(), save())}>
    <label class="field"><span>{t("Titel, für alle gemeint: Bäcker (m/w/d)", "Title, meant for everyone: Baker (m/f/d)")}</span><input bind:value={v.title} required data-first={job ? undefined : ""} /></label>
    <div class="pair">
      <label class="field"><span>{t("Ort", "Place")}</span><input bind:value={v.place} /></label>
      <label class="field"><span>{t("Stunden", "Hours")}</span><input bind:value={v.hours} placeholder={t("30 bis 40 Stunden, Frühschicht", "30 to 40 hours, early shift")} /></label>
      <label class="field"><span>{t("Gehalt, am besten eine Spanne", "Pay, best as a range")}</span><input bind:value={v.pay} placeholder={t("2.800 bis 3.200 Euro im Monat", "2,800 to 3,200 euros a month")} /></label>
      <label class="field"><span>{t("Team", "Team")}</span><input bind:value={v.team} /></label>
      <label class="field"><span>{t("Wer wählt aus?", "Who chooses?")}</span><select bind:value={v.lead}><option value="">{t("Personal", "HR")}</option>{#each staff.value?.people.filter((p) => p.stage === "here") ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    </div>
    <label class="field"><span>{t("Was braucht es wirklich? Eine Zeile je Punkt, höchstens fünf. Danach lese ich die Bewerbungen.", "What does it really need? One line each, five at most. I read the applications by these.")}</span><textarea rows="4" bind:value={v.needs}></textarea></label>
    <label class="field"><span>{t("Die Anzeige", "The ad")}</span><textarea class="ad" bind:value={v.words}></textarea></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="job" disabled={doing.now || !v.title.trim()}>{t("Speichern", "Save")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .ad {
    min-height: 240px !important;
  }
</style>
