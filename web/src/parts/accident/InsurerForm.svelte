<script lang="ts">
  // Where the company is insured against accidents, and its number there. Asked
  // once, and changed among the rules.
  import { Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import type { Snippet } from "svelte";
  import { api } from "../../api.ts";
  import { insurers } from "./accident.ts";
  let { known = "", number = "", options = insurers, ondone, children }: { /** Which one it is, if that is certain. */ known?: string; number?: string; options?: { key: string; label: string }[]; ondone: () => void; children?: Snippet } = $props();
  // svelte-ignore state_referenced_locally
  let which = $state(known), no = $state(number);
  const doing = new Doing();
  const save = () => doing.do(async () => (await api.keepRules({ accidentInsurer: which, accidentNumber: no.trim() }), ondone()), true);
</script>

<form class="stack" onsubmit={(e) => (e.preventDefault(), save())}>
  <label class="field"><span>{t("Unfallversicherung", "Accident insurer")}</span>
    <select bind:value={which} required>
      <option value="" disabled>{t("Bitte wählen", "Please choose")}</option>
      {#each options as o (o.key)}<option value={o.key}>{o.label}</option>{/each}
      {#if which && !options.some((o) => o.key === which)}<option value={which}>{which}</option>{/if}
    </select>
  </label>
  <label class="field"><span>{t("Unternehmensnummer", "Company number")}</span><input bind:value={no} required autocomplete="off" inputmode="numeric" maxlength="60" /></label>
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  <div class="acts"><button class="b p l" disabled={doing.now || !which || !no.trim()}>{t("Merken", "Keep it")}</button>{@render children?.()}</div>
</form>
