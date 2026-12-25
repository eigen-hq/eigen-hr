<script lang="ts">
  // The one thing a course was still missing.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Absence } from "../api.ts";
  import { longDay } from "../words.ts";
  import CoursePaper from "./CoursePaper.svelte";
  let { a, onclose, ondone }: { a: Absence; onclose: () => void; ondone: () => void } = $props();
  let file = $state<number>();
  // svelte-ignore state_referenced_locally
  let title = $state(a.course?.title ?? "");
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const c = (await api.showCourse({ id: a.id, file: file!, course: title.trim() || undefined })).course;
      tell(c?.answerBy && c.silence ? t(`Danke. Die Antwort kommt bis zum ${longDay(c.answerBy)}, sonst gilt es als Ja.`, `Thank you. The answer comes by ${longDay(c.answerBy)}, otherwise it counts as a yes.`) : t("Danke, jetzt ist alles da.", "Thank you, now everything is there."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={t("Die Anerkennung für deinen Kurs", "The recognition of your course")} {onclose}>
  <div class="stack">
    <p class="says">{t("Dein Bundesland muss den Kurs anerkennen. Das Blatt dazu hat der Anbieter, frag dort nach.", "Your state has to recognize the course. Who runs it has the paper, ask them for it.")}</p>
    <CoursePaper bind:file bind:title />
    {#if file && !a.course?.title}<input class="in" bind:value={title} placeholder={t("Wie heißt der Kurs?", "What is the course called?")} aria-label={t("Wie heißt der Kurs?", "What is the course called?")} />{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!file || doing.now} onclick={save}>{t("Dazulegen", "Add it")}</button>
    <button class="b q l" onclick={onclose}>{t("Später", "Later")}</button>
  {/snippet}
</Sheet>
