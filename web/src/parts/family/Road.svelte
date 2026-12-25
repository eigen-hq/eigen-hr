<script lang="ts">
  // The time around a child as one line: work, home as light, the birth as a
  // point on it, today as a mark.
  import { t } from "@cell/app";
  import type { Kid, Span } from "../../api.ts";
  import { add, between, iso, longDay, monthName } from "../../words.ts";
  let { child, parental = [], back = "" }: { child?: Kid; parental?: Span[]; back?: string } = $props();
  const today = iso(new Date());
  let wide = $state(600);
  const birth = $derived(child?.born || child?.due || "");
  const home = $derived([...(child?.rests ? [child.rests] : []), ...parental].filter((s) => s.to >= s.from).sort((a, b) => a.from.localeCompare(b.from)));
  const days = $derived([today, birth, back, ...home.flatMap((s) => [s.from, s.to])].filter(Boolean).sort());
  const from = $derived(add(days[0]!, -10)), to = $derived(add(days.at(-1)!, 14));
  const at = (d: string) => (Math.max(0, between(from, d)) / between(from, to)) * 100;
  const months = $derived.by(() => {
    const out: string[] = [];
    for (let d = add(from.slice(0, 7) + "-01", 32).slice(0, 7) + "-01"; d < add(to, -8); d = add(d, 32).slice(0, 7) + "-01") out.push(d);
    const step = Math.ceil(out.length / Math.max(2, Math.min(7, wide / 62)));
    // The last one stays only where it fits with its year.
    return out.filter((d, i) => i % step === 0 && (at(d) / 100) * wide + 58 < wide);
  });
  const says = $derived([birth && (child?.born ? t(`Geburt am ${longDay(birth)}`, `Born on ${longDay(birth)}`) : t(`Geburt um den ${longDay(birth)}`, `Birth around ${longDay(birth)}`)), ...home.map((s) => t(`zu Hause vom ${longDay(s.from)} bis ${longDay(s.to)}`, `at home from ${longDay(s.from)} to ${longDay(s.to)}`))].filter(Boolean).join(", "));
</script>

<div class="r" role="img" aria-label={says} bind:clientWidth={wide}>
  <div class="track">
    {#each home as s, i (s.from)}<i class="home" style:left="{at(s.from)}%" style:width="{at(add(s.to, 1)) - at(s.from)}%" style:--i={i}></i>{/each}
    <i class="now" style:left="{at(today)}%"></i>
    {#if birth}<i class="birth" class:here={!!child?.born} style:left="{at(birth)}%"></i>{/if}
  </div>
  <div class="months">{#each months as m, i (m)}<small style:left="{at(m)}%">{monthName(m, "short")}{#if i === 0 || m.slice(0, 4) !== months[i - 1]!.slice(0, 4)}{" "}{m.slice(0, 4)}{/if}</small>{/each}</div>
</div>

<style>
  .r {
    padding: 10px 0 0;
  }
  .track {
    position: relative;
    height: 14px;
    border-radius: 99px;
    background: color-mix(in oklch, var(--ink) 11%, transparent);
  }
  .track i {
    position: absolute;
    display: block;
  }
  .home {
    top: 0;
    bottom: 0;
    min-width: 6px;
    border-radius: 99px;
    background: var(--light);
    box-shadow: 0 0 18px -4px color-mix(in oklch, var(--g1) 70%, transparent);
    transform-origin: left;
    animation: grow 0.7s var(--ease) both;
    animation-delay: calc(var(--i) * 120ms);
  }
  .now {
    top: -5px;
    width: 2px;
    height: 24px;
    border-radius: 2px;
    background: var(--ink);
    translate: -1px 0;
  }
  .birth {
    top: 50%;
    width: 26px;
    height: 26px;
    border: 5px solid var(--surface);
    border-radius: 50%;
    background: var(--ink);
    translate: -50% -50%;
  }
  .birth.here {
    background: var(--g1);
  }
  .months {
    position: relative;
    height: 1.125rem;
    margin-top: 10px;
    overflow: hidden;
  }
  small {
    position: absolute;
    color: var(--mute);
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  @keyframes grow {
    from {
      transform: scaleX(0);
    }
  }
</style>
