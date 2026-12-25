<script lang="ts">
  // A severe disability gives a week more leave. Nobody is asked about it:
  // whoever wants to say so finds the place.
  import { Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type File } from "../api.ts";
  import { days } from "../words.ts";
  let { person, name = "", now, onclose, ondone }: { person?: string; name?: string; now?: File["severe"]; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let since = $state(now?.since ?? ""), until = $state(now?.until ?? "");
  const doing = new Doing();
  const save = (from?: string) =>
    doing.do(async () => {
      const y = await api.keepSevereDisability({ person, since: from, until: from ? until || undefined : undefined });
      tell(from && y.extra ? t(`Eingetragen. Das sind ${days(y.extra)} mehr in ${y.year}.`, `Entered. That is ${days(y.extra)} more in ${y.year}.`) : from ? t("Eingetragen.", "Entered.") : t("Gelöscht.", "Deleted."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={person ? t(`Mehr Urlaub für ${first(name)}`, `More leave for ${first(name)}`) : t("Mehr Urlaub für dich", "More leave for you")} {onclose}>
  <form class="stack" id="severe" onsubmit={(e) => (e.preventDefault(), save(since))}>
    <p class="says">{t("Mit einer Schwerbehinderung, also einem Grad von 50 oder mehr, gibt es eine Arbeitswoche Urlaub im Jahr dazu.", "With a severe disability, that is a degree of 50 or more, there is a working week of leave a year on top.")} {person ? t("Trag es nur ein, wenn es dir gesagt wurde. Sonst sieht es niemand, auch nicht die Leitung.", "Only enter it when you were told. Nobody else sees it, not even who leads them.") : t("Du musst es niemandem sagen. Trägst du es ein, sieht es nur, wer sich um das Personal kümmert.", "You do not have to tell anyone. If you enter it, only who looks after people sees it.")}</p>
    <div class="pair">
      <label class="field"><span>{t("Gültig ab", "Holds from")}</span><input type="date" bind:value={since} required /></label>
      <label class="field"><span>{t("Gültig bis, wenn es ein Ende gibt", "Holds until, if there is an end")}</span><input type="date" bind:value={until} min={since} /></label>
    </div>
    <p class="mute small">{t("Beide Tage stehen auf dem Ausweis.", "Both days are on the card.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="severe" disabled={!since || doing.now}>{t("Eintragen", "Enter it")}</button>
    {#if now}<button class="b l" disabled={doing.now} onclick={() => save()}>{t("Löschen", "Delete it")}</button>{/if}
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>
