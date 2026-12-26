<script lang="ts">
  // Something that comes with the pay once, or goes off it: said in a sentence, or put in below.
  import { Doing, first, money, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type Month } from "../api.ts";
  import { hours, monthName } from "../words.ts";
  import { cents, inHours, minutesOf, typed } from "./number.ts";
  let { m, onclose, ondone }: { m: Month; onclose: () => void; ondone: () => void } = $props();
  const f = $state({ person: "", what: "money", cents: "", minutes: "", title: "" });
  const said = new Said(f, reads("extra"), { show: { cents: typed, minutes: inHours } });
  const much = $derived((cents(f.cents) ?? 0) * (/^\s*[-−]/.test(f.cents) ? -1 : 1)), time = $derived(minutesOf(f.minutes));
  const name = $derived(first(m.rows.find((r) => r.person === f.person)?.name ?? "")), month = $derived(monthName(m.first));
  /** What the button does, in one sentence. */
  const happens = $derived(
    !name || !(f.what === "money" ? much : time) ? ""
    : f.what === "time" ? t(`${name} bekommt ${hours(time)} ausgezahlt, mit dem Lohn für ${month}. Vom Zeitkonto sind sie sofort weg.`, `${name} gets ${hours(time)} paid out, with the pay for ${month}. They leave the time account at once.`)
    : much < 0 ? t(`${name} bekommt ${money(-much)} brutto weniger, mit dem Lohn für ${month}. Das Lohnbüro liest es mit dem Monat.`, `${name} gets ${money(-much)} gross less, with the pay for ${month}. The payroll office reads it with the month.`)
    : t(`${name} bekommt ${money(much)} brutto, mit dem Lohn für ${month}. Das Lohnbüro liest es mit dem Monat.`, `${name} gets ${money(much)} gross, with the pay for ${month}. The payroll office reads it with the month.`),
  );
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      await api.keepExtra({ person: f.person, month: m.first.slice(0, 7), title: f.title.trim(), ...(f.what === "money" ? { cents: much } : { minutes: time }) });
      tell(t(`Geht mit dem Lohn für ${month} raus.`, `Goes out with the pay for ${month}.`), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={t("Einmal dazu", "A one-off")} {onclose}>
  <form class="stack" id="extra" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
    <Say {said} hint={t("Tom bekommt 500 Euro Prämie für die Messe", "Tom gets a bonus of 500 euros for the fair")} />
    <label class="field"><span>{t("Für wen?", "For whom?")}</span><select bind:value={f.person} required><option value="" disabled>{t("Wähl einen Namen", "Pick a name")}</option>{#each m.rows as r (r.person)}<option value={r.person}>{r.name}</option>{/each}</select></label>
    <div class="seg" role="radiogroup" aria-label={t("Was?", "What?")}><button type="button" role="radio" aria-checked={f.what === "money"} onclick={() => (f.what = "money")}>{t("Geld", "Money")}</button><button type="button" role="radio" aria-checked={f.what === "time"} onclick={() => (f.what = "time")}>{t("Überstunden auszahlen", "Pay out overtime")}</button></div>
    <div class="pair">
      {#if f.what === "money"}<label class="field"><span>{t("Betrag, brutto", "Amount, gross")}</span><input inputmode="text" bind:value={f.cents} required /></label>
      {:else}<label class="field"><span>{t("Stunden", "Hours")}</span><input inputmode="decimal" bind:value={f.minutes} required /></label>{/if}
      <label class="field"><span>{t("Wofür?", "What for?")}</span><input bind:value={f.title} required /></label>
    </div>
    <div class="tells" aria-live="polite">
      {#if doing.fault}<Fault fault={doing.fault} small />{:else if happens}<p class="says">{happens}</p>{/if}
    </div>
  </form>
  {#snippet foot()}<button class="b p l" form="extra" disabled={doing.now}>{t(`Zum Lohn für ${month}`, `Add to the pay for ${month}`)}</button><button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/snippet}
</Sheet>
