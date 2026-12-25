<script lang="ts">
  // One time: a leaf of a calendar and the clock beside it. With press it is a
  // choice, chosen or not.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  import { clock, dateOf, leafOf, plus } from "./meet.ts";
  let { at, minutes, zone, on = false, gone = false, press }: { at: string; minutes: number; zone: string; on?: boolean; gone?: boolean; press?: () => void } = $props();
  const l = $derived(leafOf(at, zone));
</script>

{#snippet inner()}
  <span class="leaf" aria-hidden="true"><i>{l.wd}</i><b>{l.day}</b><i>{l.month}</i></span>
  <span class="mid"><span class="vh">{dateOf(at, zone)}, </span><b>{clock(at, zone)}{t(" Uhr", "")}</b><small>{gone ? t("nicht mehr frei", "no longer free") : `${t("bis", "to")} ${clock(plus(at, minutes), zone)}`}</small></span>
{/snippet}
{#if press}<button class="time" aria-pressed={on} onclick={press}>{@render inner()}<span class="mark" aria-hidden="true">{#if on}<Icon name="check" size={13} />{:else}<Icon name="plus" size={13} />{/if}</span></button>
{:else}<span class="time" class:gone>{@render inner()}</span>{/if}

<style>
  .time {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 72px;
    padding: 8px;
    border: 0;
    border-radius: var(--r-lg);
    background: var(--field);
    color: var(--t1);
    text-align: left;
    transition: background var(--d1) var(--ease);
  }
  button.time:hover {
    background: var(--tint2);
  }
  .leaf {
    display: grid;
    flex: none;
    justify-items: center;
    align-content: center;
    width: 3.5rem;
    height: 56px;
    border-radius: var(--r-md);
    background: var(--surface);
    line-height: 1.15;
  }
  .leaf i {
    color: var(--t2);
    font-size: 0.6875rem;
    font-style: normal;
  }
  .leaf b {
    font-size: 1.1875rem;
    letter-spacing: -0.02em;
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  .mid b {
    font-weight: 600;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
  }
  .mark {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    margin-right: 4px;
    border-radius: 50%;
    color: var(--t2);
  }
  [aria-pressed="true"] .mark {
    background: var(--ink);
    color: var(--bg-page);
  }
  [aria-pressed="false"] .leaf {
    background: none;
    box-shadow: inset 0 0 0 1px var(--field);
  }
  .gone {
    color: var(--t2);
  }
  .gone .leaf b,
  .gone .mid b {
    text-decoration: line-through;
    font-weight: 500;
  }
</style>
