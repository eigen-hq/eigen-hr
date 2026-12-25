<script lang="ts">
  // A mail as it will arrive, to change right there.
  import { data, t, type CardProps } from "@cell/app";
  import { api } from "../api.ts";
  let { input, change, done }: CardProps = $props();
  const to = data(async () => (input.id ? api.getApplicant({ id: input.id }).catch(() => undefined) : undefined), ["applicants"]);
</script>

<div class="m">
  {#if to.value}<p class="small t2">{t("An", "To")} {to.value.name}, {to.value.mail}</p>{/if}
  {#if input.no && !done}<p class="says small">{to.value?.meet && !to.value.meet.over ? t("Das ist eine Absage: Die Bewerbung ist damit zu, und der Termin fällt weg.", "This is a no: it closes the application, and the date is off.") : t("Das ist eine Absage: Die Bewerbung ist damit zu.", "This is a no: it closes the application.")}</p>{/if}
  {#if done}
    <b>{input.subject}</b>
    <p class="w">{input.words}</p>
  {:else}
    <label class="field"><span>{t("Betreff", "Subject")}</span><input value={input.subject ?? ""} oninput={(e) => change({ subject: e.currentTarget.value })} /></label>
    <label class="field"><span>{t("Text", "Text")}</span><textarea value={input.words ?? ""} oninput={(e) => change({ words: e.currentTarget.value })}></textarea></label>
  {/if}
</div>

<style>
  .m {
    display: grid;
    gap: 12px;
  }
  .w {
    white-space: pre-line;
    line-height: 1.55;
  }
</style>
