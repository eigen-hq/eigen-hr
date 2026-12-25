<script lang="ts">
  // One topic across everyone as beads: lit is done, a ring still has time,
  // a dark ring is overdue. Who it is stands beside it in words, so a screen
  // reader passes it over.
  import type { Topic } from "../api.ts";
  import { stand } from "./proofs.ts";
  let { x }: { x: Topic } = $props();
  const all = $derived(x.people.toReversed());
</script>

<span class="beads" aria-hidden="true">
  {#each all as m, i (m.person)}<i class={m.state} style:--i={i} title="{m.name}: {stand(m)}"></i>{/each}
</span>

<style>
  .beads {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  i {
    display: block;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    animation: pop 0.35s var(--ease) both;
    animation-delay: calc(var(--i) * 18ms);
  }
  .ok {
    background: var(--light);
  }
  i:is(.open, .soon, .said) {
    box-shadow: inset 0 0 0 2px color-mix(in oklch, var(--ink) 38%, transparent);
  }
  .late {
    box-shadow: inset 0 0 0 3.5px var(--ink);
  }
</style>
