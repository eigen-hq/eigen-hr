<script lang="ts">
  // What everyone still has of this year's leave: the one thing nobody but the
  // company knows of the time before this app.
  import { data, Doing, num, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { days } from "../words.ts";
  import { decimal } from "./number.ts";
  let { only, onclose }: { /** Just this person. */ only?: { id: string; name: string; days: number }; onclose: () => void } = $props();
  const open = data(async () => (only ? [only] : (await api.listOpenBalances({})).people), []);
  let left = $state<Record<string, string>>({});
  const said = $derived(Object.entries(left).flatMap(([person, v]) => (decimal(v) === undefined ? [] : [{ person, left: decimal(v)! }])));
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      await api.keepBalances({ people: said });
      tell(t("Danke. Ab jetzt rechne ich den Urlaub von selbst.", "Thank you. From now on I work out the leave by myself."), { undo: true });
      onclose();
    }, true);
</script>

<Sheet title={only ? t(`Wie viel Urlaub hat ${only.name} noch?`, `How much leave does ${only.name} still have?`) : t("Wie viel Urlaub ist noch übrig?", "How much leave is left?")} {onclose}>
  <form class="stack" id="left" onsubmit={(e) => (e.preventDefault(), said.length && save())}>
    <p class="says">{t("So viele Tage sind es heute noch, samt dem Rest aus dem letzten Jahr. Geplanten Urlaub zieh nicht ab, den trägst du danach ein. Oft steht die Zahl auf der letzten Abrechnung.", "The days left as of today, with what came over from last year. Do not take off planned leave, you enter that afterwards. The number is often on the last payslip.")}</p>
    {#if open.fault}<Fault fault={open.fault} again={open.again} small />
    {:else if !open.value}<div class="wait tall"></div>
    {:else}
      <ul>
        {#each open.value as p, i (p.id)}
          <li><label><Avatar name={p.name} size={32} /><span class="mid"><b class="cut">{p.name}</b><small>{t(`${days(p.days)} im Jahr`, `${days(p.days)} a year`)}</small></span><input class="in" inputmode="decimal" bind:value={left[p.id]} data-first={i ? undefined : true} aria-label={t(`Resturlaub von ${p.name}`, `Leave left for ${p.name}`)} /><span class="t2">{t("Tage", "days")}</span></label></li>
        {:else}<Empty mood="happy" title={t("Von allen bekannt", "Known for everyone")} text={t("Hier fehlt nichts mehr.", "Nothing is missing here.")} />{/each}
      </ul>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="left" disabled={doing.now || !said.length}>{said.length > 1 ? t(`${num(said.length)} eintragen`, `Enter ${num(said.length)}`) : t("Eintragen", "Enter it")}</button>
    <button class="b q l" onclick={onclose}>{t("Später", "Later")}</button>
  {/snippet}
</Sheet>

<style>
  .tall {
    height: 160px;
  }
  label {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 0;
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  label input.in {
    flex: none;
    width: 4.75rem;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
</style>
