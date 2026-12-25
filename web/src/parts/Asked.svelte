<script lang="ts">
  // What the person asked others for and has no answer to yet: with whom it
  // lies, since when, and until when an answer is due. Nothing to do here, so
  // it stays quiet; a press opens where it can be changed or taken back.
  import Icon from "@cell/ui/Icon.svelte";
  import { day, t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import type { Asked } from "../api.ts";
  import { longDay } from "../words.ts";
  let { asked }: { asked: Asked[] } = $props();
  let whole = $state(false);
  const says = (a: Asked) => {
    const who = a.who || (a.all ? t("Alle im Team können Ja sagen", "Anyone in the team can say yes") : t("Beim Personal", "With HR"));
    const by = a.by && (a.silence ? t(`ohne Antwort bis ${longDay(a.by)} gilt es als Ja`, `without an answer by ${longDay(a.by)} it is a yes`) : a.kind === "shift" ? "" : t(`Antwort bis ${longDay(a.by)}`, `answer by ${longDay(a.by)}`));
    return [who, a.since && t(`gefragt ${day(a.since)}`, `asked ${day(a.since)}`), by].filter(Boolean).join(", ");
  };
</script>

<section class="card">
  <h2 class="ct"><Icon name="clock" />{t("Darauf wartest du", "You are waiting for")}{#if asked.length > 4 && !whole}<button class="lk end" onclick={() => (whole = true)}>{t(`Alle ${asked.length}`, `All ${asked.length}`)}</button>{/if}</h2>
  <ul>
    {#each whole ? asked : asked.slice(0, 4) as a (a.kind + a.id)}
      <li>
        {#if a.who && !a.who.includes(",")}<Avatar name={a.who} size={32} />{:else}<span class="ic"><Icon name={a.kind === "confirmation" ? "files" : a.kind === "question" ? "chat" : "team"} size={15} /></span>{/if}
        <span><a href={a.page}>{a.title}</a><small>{says(a)}</small></span>
      </li>
    {/each}
  </ul>
</section>

<style>
  ul {
    display: grid;
    gap: 14px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  li > span:last-child {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  a {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .ic {
    display: grid;
    flex: none;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--field);
  }
</style>
