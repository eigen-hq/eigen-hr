<script lang="ts">
  // Digits to type with a thumb, a knuckle or a glove. What is typed is never
  // shown, only how much of it.
  import { t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  let { length, show = false, busy = false, wrong = 0, onfull }: { length: number; /** a birthday may be read */ show?: boolean; busy?: boolean; /** counts up with every wrong one */ wrong?: number; onfull: (digits: string) => void } = $props();
  let typed = $state("");
  // Another question, or a wrong answer: from the beginning.
  $effect.pre(() => {
    void [length, wrong, onfull];
    typed = "";
  });
  const press = (d: string) => {
    if (busy || typed.length >= length) return;
    typed += d;
    if (typed.length === length) onfull(typed);
  };
  const back = () => !busy && (typed = typed.slice(0, -1));
</script>

<svelte:window onkeydown={(e) => (/^\d$/.test(e.key) ? press(e.key) : e.key === "Backspace" && back())} />
<div class="pad">
  {#key wrong}
    <!-- In words, not as a name: a name that changes is not read out. -->
    <div class="dots" class:shake={wrong > 0} role="status">
      <span class="vh">{t(`${typed.length} von ${length} Ziffern`, `${typed.length} of ${length} digits`)}</span>
      {#each { length } as _, i (i)}<i aria-hidden="true" class:on={i < typed.length} class:gap={show && i === 2}>{show ? (typed[i] ?? "") : ""}</i>{/each}
    </div>
  {/key}
  <div class="keys" class:busy>
    {#each ["1", "2", "3", "4", "5", "6", "7", "8", "9"] as d (d)}<button onclick={() => press(d)}>{d}</button>{/each}
    <span></span>
    <button onclick={() => press("0")}>0</button>
    <button class="q" onclick={back} aria-label={t("Letzte Ziffer weg", "Remove the last digit")} disabled={!typed}><Icon name="back" size={28} /></button>
  </div>
</div>

<style>
  .pad {
    display: grid;
    justify-items: center;
    gap: clamp(8px, 3dvh, 32px);
  }
  .dots {
    display: flex;
    gap: 18px;
    min-height: 40px;
    align-items: center;
  }
  i {
    display: grid;
    place-items: center;
    min-width: 22px;
    height: 22px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 2.5px var(--mute);
    font-size: 32px;
    font-style: normal;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    transition: background var(--d1) var(--ease);
  }
  i.on {
    background: var(--ink);
    box-shadow: none;
  }
  /* A birthday reads as a day and a month. */
  i:not(:empty) {
    background: none;
  }
  .gap {
    margin-left: 16px;
  }
  .keys {
    display: grid;
    grid-template-columns: repeat(3, clamp(80px, 14dvh, 116px));
    gap: clamp(8px, 1.6dvh, 14px);
  }
  button {
    height: clamp(52px, 9.8dvh, 100px);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--field);
    color: var(--ink);
    font-size: clamp(28px, 4.6dvh, 42px);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    transition: background var(--d1) var(--ease), scale var(--d1) var(--ease);
  }
  button:active:not(:disabled) {
    background: var(--ink);
    color: var(--bg-page);
    scale: 0.95;
  }
  .q {
    display: grid;
    place-items: center;
    background: none;
  }
  .q:disabled {
    visibility: hidden;
  }
  .busy {
    opacity: 0.5;
  }
  .shake {
    animation: shake 0.4s var(--ease);
  }
  @keyframes shake {
    20%,
    60% {
      translate: -12px 0;
    }
    40%,
    80% {
      translate: 12px 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .shake {
      animation: none;
    }
  }
  @media (prefers-contrast: more) {
    button:not(.q) {
      box-shadow: inset 0 0 0 2px var(--ink);
    }
  }
</style>
