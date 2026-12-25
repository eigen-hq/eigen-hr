<script lang="ts">
  // A paper goes for good: a warning that has had its time, a draft nobody
  // needs, one that got into the wrong file.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { paper, onclose, ondone }: { paper: { id: string; title: string; state: string }; onclose: () => void; ondone: () => void } = $props();
  const doing = new Doing();
  const drop = () => doing.do(async () => (await api.forgetPaper({ id: paper.id }), tell(t("Gelöscht.", "Deleted.")), onclose(), ondone()), true);
</script>

<Sheet title={t(`„${paper.title}“ löschen?`, `Delete “${paper.title}”?`)} {onclose}>
  <p class="says">{paper.state === "draft" ? t("Der Entwurf verschwindet für immer.", "The draft goes for good.") : paper.state === "withdrawn" ? t("Es verschwindet für immer, auch bei dem Menschen, der es bekommen hat. Es gilt ohnehin nicht mehr.", "It goes for good, also for who got it. It no longer holds anyway.") : t("Es verschwindet für immer, auch aus dem Verlauf. Richtig ist das bei einer Abmahnung, die ihre Zeit gehabt hat, und bei allem, was in der falschen Akte liegt.", "It goes for good, from the history too. That is right for a warning that has had its time, and for anything in the wrong file.")}</p>
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  {#snippet foot()}<button class="b p l" disabled={doing.now} onclick={drop}>{t("Für immer löschen", "Delete for good")}</button><button class="b q l" onclick={onclose}>{t("Behalten", "Keep it")}</button>{/snippet}
</Sheet>
