<script lang="ts">
  // The head of the company's papers, on the page as on the PDF: its name,
  // its address, a fine line.
  import { data } from "@cell/app";
  import { api } from "../api.ts";
  const rules = data(() => api.getRules({}), ["settings"]);
  const s = $derived(rules.value?.settings);
</script>

{#if s?.company}<div class="lh"><b>{s.company}</b><span>{[s.street, s.town].filter(Boolean).join(", ")}</span></div>{/if}

<style>
  .lh {
    display: grid;
    gap: 2px;
    margin-bottom: 2.6em;
    padding-bottom: 14px;
    border-bottom: 1px solid color-mix(in oklch, currentColor 16%, transparent);
  }
  b {
    font-size: 1.15em;
  }
  span {
    opacity: 0.72;
    font-size: 0.86em;
  }
</style>
