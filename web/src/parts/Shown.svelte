<script lang="ts">
  // What goes out with a yes: the words themselves, so nobody says yes to a
  // title. Used for papers, confirmations, job ads and texts to read.
  import Prose from "@cell/app/Prose.svelte";
  import { data, fileURL, t, type CardProps } from "@cell/app";
  import { api } from "../api.ts";
  import Glance from "./Glance.svelte";
  import { adFacts } from "../words.ts";
  let { p, input }: CardProps = $props();
  const ad = $derived(p.op === "openJob");
  const it = data(
    async () => {
      if (p.op === "openJob") {
        const j = (await api.listJobs({})).jobs.find((x) => x.id === input.id);
        return j && { href: `/jobs/${j.id}`, facts: adFacts(j).join(" | "), words: [j.words, ...(j.needs.length ? [`**${t("Das solltest du mitbringen", "What you should bring")}**`, j.needs.map((n) => `- ${n}`).join("\n")] : [])].join("\n\n"), file: false, also: j.askedBy && t(`${j.askedBy} bekommt eine Mail, dass die Anzeige online ist.`, `${j.askedBy} gets a mail that the ad is online.`) };
      }
      if (p.op === "handOutConfirmation") {
        const c = await api.getConfirmation({ id: input.id });
        return { href: `/confirmations/${c.id}`, facts: "", words: input.words || c.words, file: false };
      }
      if (p.op === "keepTrade") {
        const x = input.notToday ? undefined : await api.lookAtTrade(input as never);
        const l = x?.advice.filter((a) => !input.without?.includes(a.key)) ?? [];
        return { href: "/proofs", facts: "", words: l.map((a) => `- **${a.title}**: ${a.why}`).join("\n"), file: false };
      }
      if (p.op === "giveBriefing" || p.op === "confirmBriefing") {
        const b = input.id ? await api.getBriefing({ id: input.id }) : undefined;
        const aim = input.aim ?? b?.aim, who = [...(aim?.teams ?? []), ...(aim?.titles ?? [])].join(", ") || t("Alle", "Everyone");
        const file = input.file ?? b?.file;
        return { href: b ? `/read/${b.id}` : file ? fileURL(file) : "", facts: p.op === "giveBriefing" ? `${t("Für", "For")}: ${who}` : "", words: input.words ?? b?.words ?? "", file: !!file };
      }
      const x = await api.getPaper({ id: input.id });
      return { href: `/papers/${x.id}`, facts: "", glance: x.facts, words: x.words ?? "", file: !!x.file };
    },
    ["papers", "jobs", "confirmations", "briefings", "briefing_texts"],
  );
</script>

{#if it.value}
  {#if "glance" in it.value}<Glance facts={it.value.glance} />{/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -- it scrolls, so the keyboard has to reach it -->
  {#if it.value.words}<div class="w" tabindex="0" role="region" aria-label={ad ? t("Die Anzeige", "The ad") : t("Das Dokument", "The paper")}>{#if it.value.facts}<p class="f">{it.value.facts}</p>{/if}<Prose text={it.value.words} /></div>{/if}
  {#if "also" in it.value && it.value.also}<p class="says small">{it.value.also}</p>{/if}
  {#if it.value.href}<p><a class="lk" href={it.value.href}>{ad ? t("Zur Stelle", "To the job") : it.value.file ? t("Datei ansehen", "See the file") : t("Ganz lesen", "Read all of it")}</a></p>{/if}
{/if}

<style>
  :global(dl) + .w {
    max-height: 200px;
  }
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
