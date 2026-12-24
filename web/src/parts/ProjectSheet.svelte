<script lang="ts">
  // A project people book time on. One from the ERP is kept there.
  import { data, Doing, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Project } from "../api.ts";
  import { add, hours, iso } from "../words.ts";
  let { project, may, onclose, ondone }: { project?: Project; may: boolean; onclose: () => void; ondone?: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const outside = !!project?.source, edit = $derived(may && !outside);
  // svelte-ignore state_referenced_locally
  let name = $state(project?.name ?? ""), customer = $state(project?.customer ?? ""), billable = $state(project?.billable ?? true), acts = $state((project?.activities ?? []).map((a) => a.name).join("\n"));
  const time = data(async () => (project ? api.listProjectTime({ project: project.id, from: add(iso(new Date()), -90), to: iso(new Date()) }).catch(() => undefined) : undefined), ["bookings"]);
  const by = $derived.by(() => {
    const m = new Map<string, number>();
    for (const e of time.value?.entries ?? []) m.set(e.person.name, (m.get(e.person.name) ?? 0) + e.minutes);
    return [...m].sort((a, b) => b[1] - a[1]);
  });
  const doing = new Doing();
  const save = (open = project?.open ?? true) =>
    doing.do(async () => {
      const was = new Map((project?.activities ?? []).map((a) => [a.name, a.id]));
      await api.keepProject({ id: project?.id, number: project?.number, name: name.trim(), customer: customer.trim() || undefined, billable, open, managers: project?.managers, activities: acts.split("\n").map((x) => x.trim()).filter(Boolean).map((x) => ({ id: was.get(x), name: x })) });
      tell(open ? t("Das Projekt steht.", "The project is set.") : t("Das Projekt ist abgeschlossen.", "The project is closed."), { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={project?.name ?? t("Neues Projekt", "New project")} {onclose}>
  <div class="stack">
    {#if outside}<p class="says">{t("Dieses Projekt führt das ERP. Dort änderst du Namen, Kunden und Sätze.", "The ERP keeps this project. Change its name, customer and rates there.")}{#if project?.url} <a class="lk" href={project.url} target="_blank" rel="noreferrer">{t("Dort öffnen", "Open it there")}</a>{/if}</p>{/if}
    {#if edit}
      <label class="field"><span>{t("Wie heißt es?", "What is it called?")}</span><input bind:value={name} data-first={project ? undefined : ""} /></label>
      <label class="field"><span>{t("Für wen? Leer lassen, wenn es intern ist.", "For whom? Leave empty when it is internal.")}</span><input bind:value={customer} /></label>
      <label class="check"><input type="checkbox" bind:checked={billable} /><span>{t("Die Zeit wird dem Kunden berechnet", "The time is billed to the customer")}</span></label>
      <label class="field"><span>{t("Tätigkeiten, eine je Zeile (wenn ihr sie unterscheidet)", "Activities, one per line (if you tell them apart)")}</span><textarea rows="3" bind:value={acts}></textarea></label>
    {/if}
    {#if by.length}
      <h3>{t(`Letzte 90 Tage: ${hours(time.value!.minutes)}`, `Last 90 days: ${hours(time.value!.minutes)}`)}</h3>
      {#each by as [n, min] (n)}<div class="r"><Avatar name={n} size={26} /><span>{n}</span><b>{hours(min)}</b></div>{/each}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if edit}
      <button class="b p l" disabled={doing.now || !name.trim()} onclick={() => save()}>{project ? t("Speichern", "Save") : t("Anlegen", "Create")}</button>
      {#if project}<button class="b l" disabled={doing.now} onclick={() => save(!project.open)}>{project.open ? t("Abschließen", "Close it") : t("Wieder öffnen", "Open it again")}</button>{/if}
    {/if}
    <button class="b q l" onclick={onclose}>{edit ? t("Abbrechen", "Cancel") : t("Schließen", "Close")}</button>
  {/snippet}
</Sheet>

<style>
  h3 {
    margin-top: 6px;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .r {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .r span {
    flex: 1;
  }
</style>
