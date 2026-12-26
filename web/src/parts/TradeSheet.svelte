<script lang="ts">
  // The one question: what do you do? What follows from it is recommended as a
  // whole, each with its reason, and a yes takes all of it.
  import { data, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { onclose, ondone }: { onclose: () => void; ondone?: () => void } = $props();
  let trades = $state.raw<string[]>(), without = $state.raw<string[]>([]), noFood = $state.raw<string[]>(), atOnce = $state<boolean>();
  const look = data(() => api.lookAtTrade({ trades, noFood, atOnce }), []);
  const v = $derived(look.value);
  // What was chosen before stands there, and what was left out then stays out.
  $effect(() => {
    if (!v || trades) return;
    trades = v.watch.trades;
    if (v.watch.since && v.watch.trades.length) without = v.advice.filter((a) => !a.on).map((a) => a.key);
  });
  const flip = (l: string[], k: string) => (l.includes(k) ? l.filter((x) => x !== k) : [...l, k]);
  const n = $derived(v?.advice.filter((a) => !without.includes(a.key)).length ?? 0);
  const doing = new Doing();
  const keep = () =>
    doing.do(async () => {
      await api.keepTrade({ trades, noFood, atOnce, without: without.length ? without : undefined });
      tell(t("Ich kümmere mich darum. Alle bekommen Bescheid, was von ihnen fehlt.", "I look after it. Everyone hears what is missing from them."), { undo: true });
      ondone?.();
      onclose();
    }, true);
</script>

<Sheet title={t("In welcher Branche seid ihr?", "What trade are you in?")} wide {onclose}>
  <div class="stack">
    <p class="says">{t("Wähle alles, was passt. Danach siehst du, was das Gesetz dafür verlangt, und ich kümmere mich darum.", "Pick everything that fits. Then you see what the law asks for it, and I look after it.")}</p>
    {#if look.fault}<Fault fault={look.fault} again={look.again} small />{/if}
    <div class="acts kinds" role="group" aria-label={t("In welcher Branche seid ihr?", "What trade are you in?")}>
      {#each v?.kinds ?? [] as k (k.key)}<button class="chip" aria-pressed={!!trades?.includes(k.key)} onclick={() => ((trades = flip(trades ?? [], k.key)), (atOnce = undefined))}>{k.title}</button>{/each}
    </div>
    {#if v?.advice.length}
      {#if v.teams?.length}
        <section>
          <h3>{t("Wer arbeitet mit offenen Lebensmitteln?", "Who works with open food?")}</h3>
          <div class="acts kinds">{#each v.teams as x (x.team)}<button class="chip" aria-pressed={x.food} onclick={() => (noFood = flip(v.teams!.filter((y) => !y.food).map((y) => y.team), x.team))}>{x.team}</button>{/each}</div>
        </section>
      {/if}
      <section>
        <h3>{t("Darum kümmere ich mich dann", "This is what I look after then")}</h3>
        <ul>
          {#each v.advice as a (a.key)}
            <li><div class="mid"><b>{a.title}</b><small>{a.why}</small></div><button class="sw" role="switch" aria-checked={!without.includes(a.key)} aria-label={a.title} onclick={() => (without = flip(without, a.key))}></button></li>
          {/each}
          <li><div class="mid"><b>{t("Neue vor der ersten Stunde anmelden", "Register new people before the first hour")}</b><small>{v.atOnce ? t("In eurer Branche verlangt das Gesetz die Anmeldung, bevor jemand anfängt, Verträge auf Papier und Stunden, die nach sieben Tagen aufgeschrieben sind. Ich erinnere daran.", "In your trade the law asks for the registration before someone starts, contracts on paper, and hours noted after seven days. I remind you.") : t("Für eure Branche gilt das nicht. Habt ihr auch ein Café oder eine Baustelle, schalte es an.", "It does not hold for your trade. If you also run a café or a building site, switch it on.")}</small></div><button class="sw" role="switch" aria-checked={v.atOnce} aria-label={t("Neue vor der ersten Stunde anmelden", "Register new people before the first hour")} onclick={() => (atOnce = !v.atOnce)}></button></li>
        </ul>
      </section>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !trades?.length || !v?.advice.length} onclick={keep}>{n && trades?.length ? t("Ja, kümmer dich darum", "Yes, look after it") : t("Speichern", "Save")}</button>
    <button class="b q l" onclick={onclose}>{t("Später", "Later")}</button>
  {/snippet}
</Sheet>

<style>
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  h3 {
    margin: 14px 0 10px;
    font-size: var(--t-body);
    font-weight: 600;
  }
  li {
    display: flex;
    align-items: center;
    gap: 20px;
    padding: 12px 0;
  }
  li + li {
    border-top: 1px solid var(--field);
  }
  .mid {
    display: grid;
    flex: 1;
    gap: 2px;
    min-width: 0;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
  }
  @media (max-width: 45em) {
    .chip {
      min-height: 44px;
    }
  }
</style>
