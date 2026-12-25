<script lang="ts">
  // Someone in the family needs this person. Ten days at once, more with a
  // word ahead; nobody asks who or why.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../../api.ts";
  import { add, iso, longDay } from "../../words.ts";
  let { person, name = "", onclose, ondone }: { person?: string; name?: string; onclose: () => void; ondone: () => void } = $props();
  const today = iso(new Date());
  let first = $state(today), last = $state(today), some = $state(false), hours = $state(15);
  const quick = [[today, t("Nur heute", "Only today")], [add(today, 1), t("Heute und morgen", "Today and tomorrow")], [add(today, 6), t("Eine Woche", "A week")], [add(today, 11), t("Bis zu zehn Arbeitstage", "Up to ten working days")]] as const;
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const a = await api.careForRelative({ person, first, last, hours: some ? hours : undefined });
      tell(a.wish ? (a.state === "yes" ? t(`Bis zum ${longDay(a.last!)} steht es. Für die Zeit danach ist gefragt.`, `It holds until ${longDay(a.last!)}. The time after is asked for.`) : t(`Gefragt. Eine Antwort kommt bis zum ${longDay(a.wish.answerBy)}.`, `Asked. An answer comes by ${longDay(a.wish.answerBy)}.`)) : name ? t("Eingetragen.", "Entered.") : t("Geh und kümmere dich. Hier ist alles geregelt.", "Go and look after them. Everything is settled here."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={name ? t(`${name} wird gebraucht`, `${name} is needed`) : t("Jemand braucht dich", "Someone needs you")} {onclose}>
  <div class="stack">
    <p class="says">{name ? t("Wen und warum, trägst du nirgends ein. Die anderen sehen nur, dass jemand nicht da ist.", "Whom and why is entered nowhere. The others only see that someone is away.") : t("Für Eltern, Partner, Großeltern, Geschwister, Kinder. Wen und warum, will hier niemand wissen. Die anderen sehen nur, dass du nicht da bist.", "For parents, partners, grandparents, siblings, children. Nobody here wants to know whom or why. The others only see that you are away.")}</p>
    {#if first === today}<div class="acts">{#each quick as [d, w] (w)}<button type="button" class="chip" aria-pressed={last === d} onclick={() => (last = d)}>{w}</button>{/each}</div>{/if}
    <div class="pair">
      <label class="field"><span>{t("Vom", "From")}</span><input type="date" bind:value={first} min={person ? "" : today} /></label>
      <label class="field"><span>{t("bis", "to")}</span><input type="date" bind:value={last} min={first} /></label>
    </div>
    {#if last > add(first, 13)}
      <label class="check"><input type="checkbox" bind:checked={some} /><span>{name ? t("Einige Stunden in der Woche weiter arbeiten", "Go on working some hours a week") : t("Ich möchte dabei einige Stunden weiter arbeiten", "I would like to go on working some hours")}</span></label>
      {#if some}<label class="field"><span>{t("Stunden in der Woche", "Hours a week")}</span><input type="number" min="1" max="40" bind:value={hours} /></label>{/if}
      <p class="says small">{t("Zehn Arbeitstage im Jahr gehen sofort. Länger ist in größeren Firmen ein Recht, in kleinen eine Frage, die ihr zusammen klärt. Ich sage dir gleich, was gilt.", "Ten working days a year are possible at once. A longer time is a right in larger companies and a question in small ones. I tell you right away what holds.")}</p>
    {:else}<p class="says small">{t("Zahlt die Firma nicht weiter, springt die Pflegekasse des Angehörigen ein. Den Antrag stellst du dort, ein Anruf genügt.", "Where the company does not go on paying, the care insurer of your relative does. You apply there, a call is enough.")}</p>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!first || !last || doing.now} onclick={save}>{name ? t("Eintragen", "Enter it") : t("Ich bin nicht da", "I am away")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
</style>
