<script lang="ts">
  // The page of one thing that could not be opened. What is gone does not come
  // back by trying again: the way out leads to the others.
  import type { Fault as F } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  let { fault, again, to, all }: { fault: F; again: () => void; to: string; all: string } = $props();
</script>

{#if fault.code === "gone" || fault.code === "not-yours"}<Fault {fault}><a class="b p" href={to}>{all}</a></Fault>{:else}<Fault {fault} {again} />{/if}
