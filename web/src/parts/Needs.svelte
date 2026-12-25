<script lang="ts">
  // How many people a team needs, as a picture: a row per kind of shift, a
  // column per weekday, as high as there are people. Editable or to look at.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  import type { Need } from "../api.ts";
  import { times } from "../plan.ts";
  import { dayName, week, weekLetters } from "../words.ts";
  let { needs, edit }: { needs: Need[]; edit?: (n: Need, weekday: number, by: number) => void } = $props();
  const most = $derived(Math.max(3, ...needs.flatMap((n) => n.week)));
  const name = (n: number) => dayName(`2024-01-${String(7 + n).padStart(2, "0")}`);
</script>

{#each needs as n, i (n.id ?? i)}
  <div class="n" role="group" aria-label={times(n)}>
    {#if !edit}<p><b>{times(n)}</b>{#if n.skill}<span class="t2">{n.skill}</span>{/if}</p>{/if}
    <div class="g">
      {#each week as d, k (d)}
        <div class="d" class:none={!n.week[d]}>
          {#if edit}<button type="button" aria-label={t(`${name(d)} einer mehr`, `One more on ${name(d)}`)} onclick={() => edit(n, d, 1)}><Icon name="plus" size={12} /></button>{/if}
          <span class="bar" role="img" aria-label="{name(d)}: {n.week[d]}"><i style:height="{(n.week[d]! / most) * 100}%"></i><b>{n.week[d] || ""}</b></span>
          {#if edit}<button type="button" class="less" disabled={!n.week[d]} aria-label={t(`${name(d)} einer weniger`, `One less on ${name(d)}`)} onclick={() => edit(n, d, -1)}><i></i></button>{/if}
          <small>{weekLetters[k]}</small>
        </div>
      {/each}
    </div>
  </div>
{/each}

<style>
  .n {
    display: grid;
    gap: 10px;
  }
  .n + .n {
    margin-top: 20px;
  }
  p {
    display: flex;
    gap: 10px;
    font-variant-numeric: tabular-nums;
  }
  .g {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 6px;
  }
  .d {
    display: grid;
    justify-items: stretch;
    gap: 4px;
    text-align: center;
  }
  .bar {
    position: relative;
    display: flex;
    align-items: flex-end;
    height: 56px;
    border-radius: var(--r-md);
    background: var(--field);
    overflow: hidden;
  }
  .bar i {
    flex: 1;
    border-radius: inherit;
    background: var(--light);
    transition: height var(--d2) var(--ease);
  }
  .bar b {
    position: absolute;
    left: 50%;
    bottom: 5px;
    display: grid;
    place-items: center;
    min-width: 24px;
    height: 24px;
    padding: 0 6px;
    border-radius: 99px;
    background: var(--surface);
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
    translate: -50% 0;
  }
  .none b {
    display: none;
  }
  button {
    display: grid;
    place-items: center;
    height: 34px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--field);
  }
  button:hover {
    background: var(--tint2);
  }
  button:disabled {
    opacity: 0.4;
  }
  .less i {
    width: 10px;
    height: 1.5px;
    border-radius: 2px;
    background: currentColor;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
  }
  @media (pointer: coarse) {
    button {
      height: 44px;
    }
  }
</style>
