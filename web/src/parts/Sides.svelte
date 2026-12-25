<script lang="ts">
  // The pages of a payslip as pictures: a phone shows them in place, where
  // it would open a PDF somewhere else. A press makes them large.
  import { t } from "@cell/app";
  let { id, pages, label }: { id: string; pages: number; label: string } = $props();
  let large = $state(false);
</script>

<div class="s" class:large>
  {#each Array.from({ length: pages }, (_, i) => i + 1) as n (n)}
    <button class="pg wait" aria-label={large ? t("Kleiner", "Smaller") : t("Größer", "Larger")} onclick={() => (large = !large)}>
      <img src="/api/payslips/{id}/{n}" width="1654" height="2339" alt="{label}{pages > 1 ? t(`, Seite ${n} von ${pages}`, `, page ${n} of ${pages}`) : ''}" onload={(e) => e.currentTarget.parentElement?.classList.remove("wait")} />
    </button>
  {/each}
</div>

<style>
  .s {
    display: grid;
    gap: var(--s4);
    overflow-x: auto;
  }
  .pg {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    border-radius: var(--r-md);
    background-color: #fff;
    overflow: hidden;
    cursor: zoom-in;
  }
  .large .pg {
    width: 200%;
    cursor: zoom-out;
  }
  img {
    display: block;
    width: 100%;
    height: auto;
  }
  @media print {
    .s,
    .large .pg {
      display: block;
      width: 100%;
      overflow: visible;
    }
    .pg {
      border-radius: 0;
      break-after: page;
    }
  }
</style>
