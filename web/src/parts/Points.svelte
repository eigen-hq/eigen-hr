<script lang="ts">
  // What two people agreed on, each point with who does it and by when. A
  // press says it is done, another one takes that back.
  import Icon from "@cell/ui/Icon.svelte";
  import { daysTo, Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Point } from "../api.ts";
  import { longDay } from "../words.ts";
  let { points, who, tick = true, ondone }: { points: Point[]; who: (p: Point) => string; tick?: boolean; ondone?: () => void } = $props();
  const doing = new Doing();
  const press = (p: Point) => doing.do(async () => (await api.tickAgreement({ id: p.id!, done: !p.done }), ondone?.()), true);
  const when = (p: Point) => (p.done ? t(`erledigt am ${longDay(p.done)}`, `done on ${longDay(p.done)}`) : p.day ? (daysTo(p.day) < 0 ? t(`war bis zum ${longDay(p.day)} gedacht`, `was meant for ${longDay(p.day)}`) : t(`bis zum ${longDay(p.day)}`, `by ${longDay(p.day)}`)) : "");
</script>

{#if doing.fault}<Fault fault={doing.fault} small />{/if}
<ul>
  {#each points as p, i (p.id ?? i)}
    <li class:done={p.done}>
      {#if tick && p.id}<button class="tick" aria-pressed={!!p.done} disabled={doing.now} aria-label={p.done ? t(`${p.words}: doch nicht erledigt`, `${p.words}: not done after all`) : t(`${p.words}: erledigt`, `${p.words}: done`)} onclick={() => press(p)}><i>{#if p.done}<Icon name="check" size={12} />{/if}</i></button>
      {:else}<span class="tick" class:dim={!p.done}><i>{#if p.done}<Icon name="check" size={12} />{/if}</i></span>{/if}
      <span class="mid"><b>{p.words}</b><small>{[who(p), when(p)].filter(Boolean).join(", ")}</small></span>
    </li>
  {/each}
</ul>

<style>
  ul {
    display: grid;
    gap: 14px;
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  /* A finger needs more room than the ring shows. */
  .tick {
    flex: none;
    margin: -9px;
    padding: 9px;
    border: 0;
    border-radius: 50%;
    background: none;
  }
  .tick i {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 36%, transparent);
    transition: background var(--d1) var(--ease);
  }
  button.tick:hover i {
    background: var(--tint2);
  }
  .done .tick i {
    background: var(--ok);
    box-shadow: none;
    color: var(--bg-page);
  }
  /* Nothing to press: a dot. */
  .dim i {
    scale: 0.3;
    background: var(--mute);
    box-shadow: none;
  }
  .mid {
    display: grid;
    gap: 2px;
    min-width: 0;
    padding-top: 2px;
  }
  b {
    font-weight: 500;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .done b {
    color: var(--t2);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
