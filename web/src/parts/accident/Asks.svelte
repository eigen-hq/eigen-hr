<script lang="ts">
  // What is still open about an accident, one question at a time. "I do not
  // know" is an answer too, and nothing is lost by it.
  import { Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type AccidentAsk, type AccidentPaper } from "../../api.ts";
  import { minutes } from "../../words.ts";
  import InsurerForm from "./InsurerForm.svelte";
  let { id, asks, skipped = $bindable([]), ondone, again }: { id: string; asks: AccidentAsk[]; /** What somebody does not know. */ skipped?: string[]; ondone: (p: AccidentPaper) => void; again: () => void } = $props();
  const open = $derived(asks.filter((x) => !skipped.includes(x.field)));
  const x = $derived(open[0]);
  let word = $state(""), picked = $state.raw<string[]>([]);
  const doing = new Doing();
  const put = (value: unknown) =>
    doing.do(async () => {
      const p = await api.noteAccident({ id, [x!.field]: value });
      word = "";
      picked = [];
      ondone(p);
    }, true);
  const flip = (k: string) => (picked = k === "none" ? ["none"] : picked.includes(k) ? picked.filter((y) => y !== k) : [...picked.filter((y) => y !== "none"), k]);
  const skip = () => ((skipped = [...skipped, x!.field]), (word = ""), (picked = []), (doing.fault = undefined));
  const nobody: Record<string, string> = { witness: t("Niemand", "Nobody"), aid: t("War nicht nötig", "Nobody had to"), firm: t("Kundschaft oder Besuch", "A customer or visitor") };
  // The next question takes the place of the last: whoever types goes on typing.
  let first = true;
  function focus(box: HTMLElement) {
    if (!first) box.querySelector<HTMLElement>("input, select, button")?.focus();
    first = false;
  }
</script>

{#if x}
  {#key x.field}
    <div class="q" use:focus>
      <div>
        <p class="t-title" id="ask-{x.field}">{x.asks}</p>
        <p class="says">{x.why}</p>
      </div>
      {#if x.field === "insurer"}
        <InsurerForm known={x.known} options={x.options} ondone={again}><button type="button" class="b q l" onclick={skip}>{t("Später", "Later")}</button></InsurerForm>
      {:else if x.page}
        <div class="acts"><a class="b p l" href={x.page}>{x.field === "hours" ? t("Zum Tag", "To the day") : t("Zur Akte", "To the file")}</a><button class="b q l" onclick={skip}>{t("Später", "Later")}</button></div>
      {:else if x.options?.length}
        <div class="picks" role="group" aria-labelledby="ask-{x.field}">
          {#each x.options as o (o.key)}<button class="chip" class:on={picked.includes(o.key)} aria-pressed={x.many ? picked.includes(o.key) : undefined} disabled={doing.now} onclick={() => (x!.many ? flip(o.key) : put(o.key))}>{o.label}</button>{/each}
        </div>
        <div class="acts">{#if x.many}<button class="b p l" disabled={doing.now || !picked.length} onclick={() => put(picked)}>{t("Eintragen", "Enter it")}</button>{/if}<button class="b q l" onclick={skip}>{t("Weiß ich nicht", "I do not know")}</button></div>
      {:else}
        <form onsubmit={(e) => (e.preventDefault(), word.trim() && put(x!.field === "minute" ? minutes(word) : word))}>
          {#if x.field === "minute"}<input class="in" type="time" bind:value={word} aria-labelledby="ask-{x.field}" />
          {:else}<input class="in" bind:value={word} aria-labelledby="ask-{x.field}" autocomplete="off" maxlength="600" />{/if}
          <div class="acts">
            <button class="b p l" disabled={doing.now || !word.trim()}>{t("Eintragen", "Enter it")}</button>
            {#if nobody[x.field]}<button type="button" class="b l" disabled={doing.now} onclick={() => put(x!.field === "firm" ? "none" : nobody[x!.field])}>{nobody[x.field]}</button>{/if}
            <button type="button" class="b q l" onclick={skip}>{t("Weiß ich nicht", "I do not know")}</button>
          </div>
        </form>
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      {#if open.length > 1}<p class="mute small">{open.length === 2 ? t("Danach noch eine Frage.", "One more question after this.") : t(`Danach noch ${open.length - 1} Fragen.`, `${open.length - 1} more questions after this.`)}</p>{/if}
    </div>
  {/key}
{/if}

<style>
  .q,
  form {
    display: grid;
    gap: 14px;
  }
  .says {
    margin-top: 4px;
  }
  .picks {
    display: grid;
    gap: 8px;
  }
  .chip {
    min-height: 44px;
    padding: 10px 16px;
    border-radius: var(--r-md);
    font-size: var(--t-body);
    text-align: left;
  }
  .in {
    min-height: 44px;
  }
</style>
