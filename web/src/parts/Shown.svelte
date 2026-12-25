<script lang="ts">
  // What goes out with a yes: the words themselves, so nobody says yes to a
  // title. Used for papers, confirmations and job ads.
  import Prose from "@cell/app/Prose.svelte";
  import { data, t, type CardProps } from "@cell/app";
  import { api } from "../api.ts";
  let { p, input }: CardProps = $props();
  const ad = $derived(p.op === "openJob");
  const it = data(
    async () => {
      if (p.op === "openJob") {
        const j = (await api.listJobs({})).jobs.find((x) => x.id === input.id);
        return j && { href: `/jobs/${j.id}`, facts: [j.place, j.hours, j.pay].filter(Boolean).join(" | "), words: [j.words, ...(j.needs.length ? [j.needs.map((n) => `- ${n}`).join("\n")] : [])].join("\n\n"), file: false };
      }
      if (p.op === "handOutConfirmation") {
        const c = await api.getConfirmation({ id: input.id });
        return { href: `/confirmations/${c.id}`, facts: "", words: input.words || c.words, file: false };
      }
      const x = await api.getPaper({ id: input.id });
      return { href: `/papers/${x.id}`, facts: "", words: x.words ?? "", file: !!x.file };
    },
    ["papers", "jobs", "confirmations"],
  );
</script>

{#if it.value}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -- it scrolls, so the keyboard has to reach it -->
  {#if it.value.words}<div class="w" tabindex="0" role="region" aria-label={ad ? t("Die Anzeige", "The ad") : t("Das Dokument", "The paper")}>{#if it.value.facts}<p class="f">{it.value.facts}</p>{/if}<Prose text={it.value.words} /></div>{/if}
  <p><a class="lk" href={it.value.href}>{ad ? t("Zur Stelle", "To the job") : it.value.file ? t("Datei ansehen", "See the file") : t("Ganz lesen", "Read all of it")}</a></p>
{/if}

<style>
  .w {
    max-height: 300px;
    overflow: auto;
    padding: 16px 18px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
    line-height: 1.55;
  }
  .f {
    margin-bottom: 0.8em;
    color: var(--t2);
  }
</style>
