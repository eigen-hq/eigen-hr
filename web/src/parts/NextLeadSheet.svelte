<script lang="ts">
  // Who leads a team once its lead has left: a name is there already, and it
  // comes about on the day after by itself.
  import { Doing, first, list, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type File, type Mate } from "../api.ts";
  import { longDay } from "../words.ts";
  let { file, people, onclose, ondone }: { file: File; people: Mate[]; onclose: () => void; ondone: () => void } = $props();
  const p = $derived(file.person);
  const team = $derived(people.filter((x) => x.lead === p.id).map((x) => first(x.name)));
  const can = $derived(people.filter((x) => x.id !== p.id && x.mail && x.stage === "here"));
  // svelte-ignore state_referenced_locally
  let lead = $state(file.person.lead);
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      tell((await api.keepStandIn({ person: p.id, standIn: lead })).says, { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={t(`Wer leitet danach ${list(team)}?`, `Who leads ${list(team)} afterwards?`)} {onclose}>
  <form class="stack" id="next" onsubmit={(e) => (e.preventDefault(), save())}>
    <p class="says">{t(`${first(p.name)} geht am ${longDay(p.end!)}. Am Tag danach stelle ich um, sage allen Bescheid, und bis dahin springt der neue Name ein, wenn ${first(p.name)} weg ist.`, `${first(p.name)} leaves on ${longDay(p.end!)}. The day after I change it and tell everyone, and until then the new name stands in when ${first(p.name)} is away.`)}</p>
    <label class="field"><span>{t("Neue Leitung", "New lead")}</span><select bind:value={lead} required data-first><option value="" disabled>{t("Bitte wählen", "Please pick")}</option>{#each can as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="next" disabled={doing.now || !lead}>{t("So eintragen", "Enter it like this")}</button>
    <button class="b q l" onclick={onclose}>{t("Später", "Later")}</button>
  {/snippet}
</Sheet>
