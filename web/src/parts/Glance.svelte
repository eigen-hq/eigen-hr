<script lang="ts">
  // What a contract settles, at a glance: three pages say it for the law, these
  // lines say it for whoever has to see whether the numbers are right.
  import type { Paper } from "../api.ts";
  let { facts }: { facts: Paper["facts"] } = $props();
</script>

{#if facts?.length}<dl>{#each facts as f (f.what)}<dt>{f.what}</dt><dd>{f.is}</dd>{/each}</dl>{/if}

<style>
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 6px 20px;
  }
  dt {
    color: var(--t2);
  }
  dd {
    overflow-wrap: anywhere;
    font-variant-numeric: tabular-nums;
  }
</style>
