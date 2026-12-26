<script lang="ts">
  // What somebody is handed: the others with this job had the same, one more
  // thing is one line.
  import { data, Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { person, name, onclose, ondone }: { person: string; name: string; onclose: () => void; ondone?: () => void } = $props();
  const usual = data(() => api.suggestThings({ person }), []);
  const some = [t("Schlüssel", "Key"), t("Arbeitskleidung", "Work clothes"), t("Kassencode", "Till code"), t("Handy", "Phone"), t("Firmenkarte", "Company card")];
  const known = $derived(usual.value?.things.length ? usual.value.things : some);
  let off = $state.raw<string[]>([]), on = $state.raw<string[]>([]), more = $state("");
  // What the others had is chosen already, the general ideas are not.
  const picked = $derived([...known.filter((x) => (usual.value?.things.length ? !off.includes(x) : on.includes(x))), ...more.split(",").map((x) => x.trim()).filter(Boolean)]);
  const flip = (x: string) => (usual.value?.things.length ? (off = off.includes(x) ? off.filter((y) => y !== x) : [...off, x]) : (on = on.includes(x) ? on.filter((y) => y !== x) : [...on, x]));
  const doing = new Doing();
  const give = () =>
    doing.do(async () => {
      await api.handOutThings({ person, things: picked });
      tell(t(`Eingetragen. ${first(name)} bestätigt es mit einem Druck.`, `Entered. ${first(name)} confirms it with one press.`), { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={t(`Was bekommt ${first(name)}?`, `What does ${first(name)} get?`)} {onclose}>
  <form class="stack" id="hand" onsubmit={(e) => (e.preventDefault(), picked.length && give())}>
    {#if usual.value?.things.length}<p class="says">{t("Das hatten die Letzten mit dieser Arbeit auch.", "The last ones with this job had the same.")}</p>{/if}
    <div class="acts" role="group" aria-label={t("Dinge", "Things")}>{#each known as x (x)}<button type="button" class="chip" aria-pressed={picked.includes(x)} onclick={() => flip(x)}>{x}</button>{/each}</div>
    <label class="field"><span>{t("Noch etwas? Mehreres mit Komma", "Anything else? Several with a comma")}</span><input bind:value={more} placeholder={t("Schlüssel Lager, Spind 4", "Store room key, locker 4")} /></label>
    {#if usual.fault || doing.fault}<Fault fault={(doing.fault ?? usual.fault)!} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="hand" disabled={doing.now || !picked.length}>{picked.length > 1 ? t(`${picked.length} Dinge als ausgegeben eintragen`, `Enter ${picked.length} things as handed out`) : t("Als ausgegeben eintragen", "Enter it as handed out")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  @media (max-width: 45em) {
    .chip {
      min-height: 44px;
    }
  }
</style>
