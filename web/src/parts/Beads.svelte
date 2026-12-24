<script lang="ts">
  // A year of leave as beads, one per day: taken is spent, planned glows,
  // asked is an outline, and what is left is still in the box.
  import { t } from "@cell/app";
  import type { LeaveYear } from "../api.ts";
  import { days } from "../words.ts";
  let { y, words = true }: { y: LeaveYear; words?: boolean } = $props();
  const all = $derived(Math.max(0, Math.ceil(y.taken + y.planned + y.asked + Math.max(0, y.left - y.asked))));
  const state = (i: number) => (i < y.taken ? "taken" : i < y.taken + y.planned ? "planned" : i < y.taken + y.planned + y.asked ? "asked" : "left");
  const free = $derived(Math.max(0, y.left - y.asked));
</script>

<div class="beads" role="img" aria-label={t(`${days(y.taken)} genommen, ${days(y.planned)} geplant, ${days(y.asked)} angefragt, ${days(free)} frei`, `${days(y.taken)} taken, ${days(y.planned)} planned, ${days(y.asked)} asked for, ${days(free)} free`)}>
  {#each { length: Math.min(all, 60) } as _, i (i)}<i class={state(i)} style:--i={i}></i>{/each}
</div>
{#if words}
  <p class="w">
    {#if y.taken}<span><i class="taken"></i>{days(y.taken)} {t("genommen", "taken")}</span>{/if}
    {#if y.planned}<span><i class="planned"></i>{days(y.planned)} {t("geplant", "planned")}</span>{/if}
    {#if y.asked}<span><i class="asked"></i>{days(y.asked)} {t("angefragt", "asked for")}</span>{/if}
    <span><i class="left"></i>{y.unsure ? t(`höchstens ${days(free)} frei`, `at most ${days(free)} free`) : `${days(free)} ${t("noch frei", "still free")}`}</span>
  </p>
{/if}

<style>
  .beads {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  i {
    display: block;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: var(--field);
  }
  .beads i {
    animation: pop 0.35s var(--ease) both;
    animation-delay: calc(var(--i) * 14ms);
  }
  .taken {
    background: color-mix(in oklch, var(--ink) 34%, transparent);
  }
  .planned {
    background: var(--light);
    box-shadow: 0 0 12px -2px color-mix(in oklch, var(--g1) 60%, transparent);
  }
  .asked {
    background: none;
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .left {
    background: color-mix(in oklch, var(--ink) 11%, transparent);
  }
  .w {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin-top: 14px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .w span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .w i {
    width: 9px;
    height: 9px;
  }
</style>
