<script lang="ts" module>
  /** The hours a set of days needs on its axis, so all of them share one. */
  export function axis(all: { from: number; to: number }[], least = [7 * 60, 17 * 60]) {
    const from = Math.min(least[0]!, ...all.map((s) => s.from)), to = Math.max(least[1]!, ...all.map((s) => s.to));
    return { from: Math.max(0, Math.floor(from / 60) * 60 - 30), to: Math.min(1440, Math.ceil(to / 60) * 60 + 30) };
  }
</script>

<script lang="ts">
  // A day as light: when it began, where the break was, when it ended. What
  // is only a suggestion is an outline; what is being worked now still grows.
  import { clock } from "../words.ts";
  type S = { from: number; to: number };
  let { work, idea = false, running = false, now, range, ticks = false, height = 16, label = "" }: { work: S[]; idea?: boolean; running?: boolean; /** The minute it is, on today's bar. */ now?: number; range: S; ticks?: boolean; height?: number; label?: string } = $props();
  const at = (m: number) => `${((m - range.from) / (range.to - range.from)) * 100}%`;
  const wide = (a: number, b: number) => `${((b - a) / (range.to - range.from)) * 100}%`;
  const step = $derived(range.to - range.from > 13 * 60 ? 180 : 120);
  const marks = $derived(Array.from({ length: Math.floor((range.to - range.from) / step) + 1 }, (_, i) => Math.ceil(range.from / step) * step + i * step).filter((m) => m <= range.to));
</script>

<div class="d" class:ticks style:--h="{height}px" role="img" aria-label={label || work.map((s) => `${clock(s.from)}–${clock(s.to)}`).join(", ")}>
  <i class="track"></i>
  {#each marks as m (m)}<i class="mark" style:left={at(m)}></i>{#if ticks}<small style:left={at(m)}>{m / 60}</small>{/if}{/each}
  {#each work as s, i (i)}
    <i class="s" class:idea class:live={running && i === work.length - 1} style:left={at(s.from)} style:width={wide(s.from, Math.max(s.to, s.from + 6))} style:--i={i}></i>
  {/each}
  {#if now !== undefined && now >= range.from && now <= range.to}<i class="now" style:left={at(now)}></i>{/if}
</div>

<style>
  .d {
    position: relative;
    height: var(--h);
    min-width: 0;
  }
  .ticks {
    margin-bottom: 22px;
  }
  i {
    position: absolute;
    display: block;
  }
  .track {
    inset: 0;
    border-radius: var(--r-pill);
    background: var(--field);
  }
  .mark {
    top: 0;
    bottom: 0;
    width: 1px;
    background: color-mix(in oklch, var(--ink) 9%, transparent);
  }
  small {
    position: absolute;
    top: calc(100% + 6px);
    transform: translateX(-50%);
    color: var(--mute);
    font-size: var(--t-micro);
    font-variant-numeric: tabular-nums;
  }
  .s {
    top: 0;
    bottom: 0;
    border-radius: var(--r-pill);
    background: var(--light);
    box-shadow: 0 0 18px -4px color-mix(in oklch, var(--g1) 60%, transparent);
    transform-origin: left;
    animation: growx 0.7s var(--ease) both;
    animation-delay: calc(var(--i) * 90ms);
  }
  .idea {
    background: none;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 42%, transparent);
  }
  .live {
    border-radius: 99px 3px 3px 99px;
  }
  .now {
    top: -4px;
    bottom: -4px;
    width: 2px;
    margin-left: -1px;
    border-radius: 2px;
    background: var(--ink);
  }
</style>
