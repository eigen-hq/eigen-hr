<script lang="ts">
  // Speaking instead of typing, where the cell has a model that listens.
  import { untrack } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { t, wrong, type Me } from "@cell/app";
  import { canSpeak, listen, type Listening } from "@cell/app/voice";
  let { me, onsaid }: { me: Me; onsaid: (words: string) => void } = $props();
  let ear = $state.raw<Listening>(), writing = $state(false);
  async function press() {
    try {
      if (!ear) return void (ear = await listen());
      const now = ear;
      ear = undefined;
      writing = true;
      onsaid((await now.stop()).trim());
    } catch (e) {
      wrong(e);
    } finally {
      writing = false;
    }
  }
  $effect(() => () => untrack(() => ear)?.cancel());
</script>

{#if me.speech && canSpeak}<button type="button" class="b l" aria-pressed={!!ear} disabled={writing} onclick={press}><Icon name={ear ? "stop" : "mic"} size={16} />{writing ? t("Ich schreibe mit", "Writing it down") : ear ? t("Fertig", "Done") : t("Sprechen", "Speak")}</button>{/if}
