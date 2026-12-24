<script lang="ts">
  // Other hours, other pay, an end or none: from a day on. The past keeps
  // what held then, and the paper for it writes itself.
  import { Doing, first, go, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type File } from "../api.ts";
  import { contracts, iso, week, weekLetters } from "../words.ts";
  import { cents, typed } from "./number.ts";
  let { file, onclose, ondone }: { file: File; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const now = file.terms.at(-1), soon = new Date(new Date().getFullYear(), new Date().getMonth() + 1, 1), dec = t(",", ".");
  // svelte-ignore state_referenced_locally
  let since = $state(now ? iso(soon) : (file.person.start ?? "")), kind = $state(now?.kind ?? "open"), until = $state(now?.until ?? ""), pay = $state(typed(now?.pay)), per = $state(now?.payPer ?? "month"), leave = $state(now ? String(now.leave).replace(".", dec) : ""), why = $state(""), notice = $state(now?.notice ?? 0), paper = $state(!!now);
  let each = $state((now?.week ?? [0, 480, 480, 480, 480, 480, 0]).map((m) => (m ? String(m / 60).replace(".", dec) : "")));
  const min = (v: string) => Math.round((Number(v.replace(",", ".")) || 0) * 60);
  const sum = $derived(each.reduce((a, x) => a + min(x), 0) / 60);
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      await api.setTerms({ person: file.person.id, since: since || undefined, kind, until: kind === "open" ? undefined : until || undefined, week: each.map(min), leave: leave ? Number(leave.replace(",", ".")) : undefined, pay: cents(pay), payPer: per, notice, why: why.trim() || undefined });
      tell(t("Eingetragen.", "Entered."), { undo: true });
      ondone();
      onclose();
      if (paper) void go("/papers/" + (await api.draftContract({ person: file.person.id })).id);
    }, true);
</script>

<Sheet title={now ? t(`Was gilt für ${first(file.person.name)}?`, `What holds for ${first(file.person.name)}?`) : t("Stunden und Gehalt", "Hours and pay")} {onclose}>
  <form class="stack" id="terms" onsubmit={(e) => (e.preventDefault(), save())}>
    <div class="pair">
      <label class="field"><span>{t("Ab wann?", "From when?")}</span><input type="date" bind:value={since} min={file.person.start} required /></label>
      <label class="field"><span>{t("Vertrag", "Contract")}</span><select bind:value={kind}>{#each Object.entries(contracts) as [k, w] (k)}<option value={k}>{t(w.de, w.en)}</option>{/each}</select></label>
      {#if kind !== "open"}<label class="field"><span>{t("Endet am", "Ends on")}</span><input type="date" bind:value={until} min={since} required={kind === "fixed"} /></label>{/if}
    </div>
    <div class="field"><span>{t(`Stunden je Tag, zusammen ${String(Math.round(sum * 100) / 100).replace(".", dec)} in der Woche`, `Hours a day, ${Math.round(sum * 100) / 100} a week in all`)}</span>
      <div class="wk">{#each week as d, i (d)}<label><small>{weekLetters[i]}</small><input class="in" inputmode="decimal" bind:value={each[d]} placeholder="0" /></label>{/each}</div>
    </div>
    <div class="pair">
      <label class="field"><span>{per === "hour" ? t("Lohn je Stunde", "Pay an hour") : t("Gehalt im Monat", "Pay a month")}</span><input inputmode="decimal" bind:value={pay} /></label>
      <div class="field"><span>{t("Bezahlt wird", "Paid")}</span><div class="seg" role="radiogroup" aria-label={t("Bezahlt wird", "Paid")}><button type="button" role="radio" aria-checked={per === "month"} onclick={() => (per = "month")}>{t("im Monat", "monthly")}</button><button type="button" role="radio" aria-checked={per === "hour"} onclick={() => (per = "hour")}>{t("je Stunde", "hourly")}</button></div></div>
      <label class="field"><span>{t("Urlaubstage im Jahr", "Days of leave a year")}</span><input inputmode="decimal" bind:value={leave} /></label>
      <label class="field"><span>{t("Kündigungsfrist", "Notice")}</span><select bind:value={notice}><option value={0}>{t("wie im Gesetz", "as the law says")}</option>{#each [1, 2, 3, 4, 6] as n (n)}<option value={n}>{n === 1 ? t("1 Monat zum Monatsende", "1 month to the end of a month") : t(`${n} Monate zum Monatsende`, `${n} months to the end of a month`)}</option>{/each}</select></label>
    </div>
    <label class="field"><span>{t("Was ändert sich und warum? Steht nur in der Akte.", "What changes and why? It stands in the file only.")}</span><input bind:value={why} /></label>
    <label class="check"><input type="checkbox" bind:checked={paper} /><span>{t("Danach gleich das Schreiben dazu ansehen", "Look at the paper for it right after")}</span></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="terms" disabled={doing.now || !sum}>{t("Eintragen", "Enter it")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .wk {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 6px;
  }
  .wk label {
    display: grid;
    gap: 4px;
    justify-items: center;
  }
  .wk .in {
    padding: 8px 2px;
    text-align: center;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
