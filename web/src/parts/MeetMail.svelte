<script lang="ts">
  // The times an agent wants to send, before the yes: what the person sees here
  // is what goes out, so times nobody named are looked up and kept.
  import { onMount } from "svelte";
  import { t, type CardProps } from "@cell/app";
  import { api, type Applicant } from "../api.ts";
  import Leaf from "./Leaf.svelte";
  let { input, change, done }: CardProps = $props();
  let v = $state.raw<{ to: Applicant; zone: string; note?: string | null; who?: string }>();
  onMount(async () => {
    const [to, l] = await Promise.all([api.getApplicant({ id: input.id }), api.findInterviewTimes({ id: input.id, kind: input.kind, minutes: input.minutes, with: input.with, part: input.part, from: input.from }).catch(() => undefined)]);
    if (l && !done) change({ times: input.times?.length ? input.times : l.times, minutes: l.minutes, kind: l.kind, with: l.with, place: input.place ?? l.place, ...(input.agreed ? {} : { subject: input.subject ?? l.subject, words: input.words ?? l.words }) });
    v = { to, zone: l?.zone ?? to.meet?.zone ?? "UTC", note: l?.note, who: l?.name };
  });
</script>

<div class="m">
  {#if v}<p class="small t2">{t("An", "To")} {v.to.name}{v.to.mail ? `, ${v.to.mail}` : ""}{#if v.who}. {t(`Das Gespräch führt ${v.who}.`, `${v.who} meets them.`)}{/if}</p>
    {#if input.told}<p class="says small">{t("Es geht keine Mail hinaus.", "No mail goes out.")}</p>{/if}
    <div class="times">{#each input.times ?? [] as x (x)}<Leaf at={x} minutes={input.minutes ?? 60} zone={v.zone} on press={done || input.times.length < 2 ? undefined : () => change({ times: input.times.filter((y: string) => y !== x) })} />{/each}</div>
    {#if v.note}<p class="says small">{v.note}</p>{/if}
  {/if}
  {#if done}<p class="w">{input.words}</p>
  {:else if !input.agreed}
    <label class="field"><span>{t("Betreff", "Subject")}</span><input value={input.subject ?? ""} oninput={(e) => change({ subject: e.currentTarget.value })} /></label>
    <label class="field"><span>{t("So beginnt die Mail, die Zeiten und der Link folgen", "How the mail begins, the times and the link follow")}</span><textarea value={input.words ?? ""} oninput={(e) => change({ words: e.currentTarget.value })}></textarea></label>
  {/if}
</div>

<style>
  .m {
    display: grid;
    gap: 12px;
  }
  .times {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 12.5rem), 1fr));
    gap: 8px;
  }
  .w {
    white-space: pre-line;
    line-height: 1.55;
  }
</style>
