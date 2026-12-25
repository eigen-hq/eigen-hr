<script lang="ts">
  // The tablet on the wall: the time, and the first names of who uses it. Who
  // taps theirs gets their own few seconds, then it is everyone's again.
  import { onMount } from "svelte";
  import Avatar from "@cell/app/Avatar.svelte";
  import { t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { clock, settle, type Face } from "./clock.svelte.ts";
  import Mine from "./Mine.svelte";
  let who = $state.raw<Face>();
  let full = $state(!!document.fullscreenElement || matchMedia("(display-mode: fullscreen), (display-mode: standalone)").matches);
  const safe = typeof crypto !== "undefined" && !!crypto.subtle;
  onMount(settle);
  const people = $derived(clock.page?.people ?? []);
  // Few faces are big ones: everyone fits without scrolling as long as it can be.
  const size = $derived(people.length > 24 ? "s" : people.length > 12 ? "m" : "l");
  const fill = async () => {
    await document.documentElement.requestFullscreen({ navigationUI: "hide" }).catch(() => undefined);
    full = !!document.fullscreenElement;
  };
</script>

<svelte:head><title>{clock.page?.name ?? t("Uhr", "Clock")}</title></svelte:head>
<svelte:document onfullscreenchange={() => (full = !!document.fullscreenElement)} oncontextmenu={(e) => e.preventDefault()} />

{#if clock.closed || !safe}
  <main class="mid">
    <Mascot mood="sleep" size={88} />
    <h1 class="t-title">{clock.closed?.message ?? t("Diese Uhr braucht eine sichere Adresse.", "This clock needs a secure address.")}</h1>
    <p class="says">{clock.closed ? `${clock.closed.detail} ${clock.closed.next}` : t("Öffne den Link so, wie er in den Einstellungen steht, mit https am Anfang.", "Open the link the way it stands in the settings, beginning with https.")}</p>
  </main>
{:else if !clock.page}
  <main class="mid">
    <Mascot mood={clock.online ? "neutral" : "worry"} size={88} />
    {#if !clock.online}
      <h1 class="t-title">{t("Einmal brauche ich das Netz.", "I need the network once.")}</h1>
      <p class="says">{t("Danach geht diese Uhr auch ohne. Ich versuche es von selbst weiter.", "After that this clock works without it. I keep trying by myself.")}</p>
    {/if}
  </main>
{:else if who}
  {#key who.id}<Mine {who} onclose={() => (who = undefined)} />{/key}
{:else}
  <main class="wall">
    <header>
      <p class="where">{clock.page.name}</p>
      <time class="now">{clock.time()}</time>
      <p class="date">{clock.date()}</p>
      {#if !clock.online || clock.kept.length}
        <p class="net" role="status"><Icon name="net" size={18} />{clock.online ? t("Ich trage gerade nach, was ohne Netz gedrückt wurde.", "I am sending what was pressed without a network.") : t("Gerade kein Netz. Drück ruhig, ich merke mir die Zeit.", "No network right now. Go ahead, I remember the time.")}</p>
      {/if}
    </header>
    <section class="faces {size}">
      <h1>{t("Tipp auf deinen Namen.", "Tap your name.")}</h1>
      {#each people as p (p.id)}
        <button onclick={() => (who = p)}><Avatar name={`${p.name} ${p.short.slice(1)}`} /><span>{p.name}</span></button>
      {:else}<p class="says">{t("Hier ist noch niemand eingetragen. Sobald jemand im Team ist, steht der Name hier.", "Nobody is on this clock yet. As soon as someone is in the team, the name appears here.")}</p>{/each}
    </section>
    {#if !full && document.fullscreenEnabled}<button class="full" onclick={fill}><Icon name="full" size={18} />{t("Ganzer Bildschirm", "Full screen")}</button>{/if}
  </main>
{/if}

<style>
  :global(html),
  :global(body) {
    min-height: 100%;
    background: var(--bg-page);
    overscroll-behavior: none;
    touch-action: manipulation;
    user-select: none;
    -webkit-user-select: none;
    -webkit-tap-highlight-color: transparent;
  }
  :global(body) {
    color: var(--ink);
    font-size: 1.125rem;
  }
  main {
    min-height: 100dvh;
    padding: max(24px, env(safe-area-inset-top)) max(24px, env(safe-area-inset-right)) max(24px, env(safe-area-inset-bottom)) max(24px, env(safe-area-inset-left));
  }
  .mid {
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 16px;
    text-align: center;
  }
  .mid .says {
    max-width: 44ch;
  }
  .wall {
    display: grid;
    grid-template: auto 1fr auto / minmax(0, 1fr);
    gap: clamp(20px, 5dvh, 56px);
  }
  header {
    display: grid;
    justify-items: center;
    align-content: center;
    text-align: center;
  }
  .where,
  .date {
    color: var(--t2);
    font-size: clamp(1.125rem, 2.4vmin, 1.625rem);
  }
  .now {
    font-size: clamp(5.25rem, 24vmin, 16.25rem);
    font-weight: 700;
    line-height: 1.02;
    letter-spacing: -0.045em;
    font-variant-numeric: tabular-nums;
  }
  .net {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 18px;
    padding: 10px 18px;
    border-radius: var(--r-pill);
    background: var(--field);
    text-align: left;
    line-height: 1.35;
  }
  .faces {
    display: flex;
    flex-wrap: wrap;
    align-content: center;
    justify-content: center;
    gap: clamp(4px, 1.6vmin, 16px);
    width: 100%;
    max-width: 1000px;
    margin: 0 auto;
  }
  h1 {
    width: 100%;
    margin-bottom: 8px;
    color: var(--t2);
    font-size: clamp(1.125rem, 2.4vmin, 1.5rem);
    font-weight: 500;
    text-align: center;
  }
  .mid h1 {
    color: var(--ink);
    font-size: clamp(1.625rem, 5vmin, 2.5rem);
    font-weight: 700;
  }
  .l {
    --face: max(72px, min(21vw, 16vh, 132px));
  }
  .m {
    --face: max(60px, min(17vw, 11vh, 92px));
  }
  .s {
    --face: max(52px, min(14vw, 8vh, 68px));
  }
  .faces button {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 12px;
    width: calc(var(--face) + clamp(28px, 6vmin, 60px));
    padding: 14px 6px;
    border: 0;
    border-radius: var(--r-lg);
    background: none;
    color: inherit;
    font-size: clamp(1.125rem, 2.6vmin, 1.5rem);
    font-weight: 600;
    transition: background var(--d1) var(--ease), scale var(--d1) var(--ease);
  }
  .faces button:active {
    background: var(--field);
    scale: 0.96;
  }
  .faces :global(.a) {
    --sz: var(--face) !important;
  }
  .faces span {
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .full {
    justify-self: center;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 48px;
    padding: 0 18px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--field);
    color: var(--t2);
    font-size: 0.9375rem;
  }
  /* A tablet lying down: the time to the left, the people to the right. */
  @media (orientation: landscape) and (min-width: 700px) {
    .wall {
      grid-template: 1fr auto / minmax(0, 1fr) minmax(0, 1fr);
      align-items: center;
      column-gap: 4vw;
    }
    .now {
      font-size: clamp(5.25rem, min(30vmin, 15.5vw), 17.5rem);
    }
    .faces {
      grid-row: 1 / -1;
      grid-column: 2;
    }
  }
  @media (max-width: 480px) {
    .wall {
      padding-inline: 10px;
    }
  }
  @media (prefers-contrast: more) {
    .where,
    .date {
      color: var(--ink);
    }
    .faces button,
    .net {
      box-shadow: inset 0 0 0 2px var(--ink);
    }
  }
</style>
