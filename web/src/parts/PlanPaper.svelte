<script lang="ts">
  // The plan for the wall: A4 across, black on white, readable from a step
  // away. It only shows on paper.
  import { shortDay, t, time } from "@cell/app";
  import type { Plan } from "../api.ts";
  import { times, weekOf } from "../plan.ts";
  import { dayName, holiday } from "../words.ts";
  let { plan }: { plan: Plan } = $props();
  const at = (person: string | undefined, day: string) => plan.shifts.filter((s) => s.person === person && s.day === day);
  const now = new Date().toISOString(), as = `${shortDay(now)}, ${time(now)}`;
  /** Beside the page and not in it, so nothing of the page is on the sheet. */
  function alone(box: HTMLElement) {
    document.body.append(box);
    return { destroy: () => box.remove() };
  }
  const people = $derived(plan.people.filter((p) => plan.shifts.some((s) => s.person === p.id)));
</script>

<div class="paper" aria-hidden="true" use:alone>
  <header><h2>{plan.team}</h2><p>{weekOf(plan.monday)}</p></header>
  <table class:many={people.length > 9}>
    <thead><tr><td></td>{#each plan.days as d (d.day)}<th>{dayName(d.day, "short")} {+d.day.slice(8)}.{#if d.holiday}<small>{holiday(d.holiday)}</small>{/if}</th>{/each}</tr></thead>
    <tbody>
      {#each people as p (p.id)}<tr><th>{p.name}</th>{#each plan.days as d (d.day)}<td>{#each at(p.id, d.day) as s (s.id)}<b>{times(s)}</b>{/each}</td>{/each}</tr>{/each}
      {#if plan.shifts.some((s) => !s.person)}<tr class="open"><th>{t("Wer kann?", "Who can?")}</th>{#each plan.days as d (d.day)}<td>{#each at(undefined, d.day) as s (s.id)}<b>{times(s)}</b>{/each}</td>{/each}</tr>{/if}
    </tbody>
  </table>
  <footer>{plan.state === "out" ? t(`Stand ${as}. Was sich danach ändert, steht in der App.`, `As of ${as}. What changes later is in the app.`) : t("Entwurf, noch nicht ans Team geschickt.", "A draft, not sent to the team yet.")}</footer>
</div>

<style>
  .paper {
    display: none;
  }
  @page plan {
    size: A4 landscape;
    margin: 10mm;
  }
  @media print {
    :global(:root:has(> body > .paper)),
    :global(body:has(> .paper)) {
      background: #fff !important;
      color-scheme: light;
    }
    :global(body:has(> .paper) > :not(.paper)) {
      display: none !important;
    }
    .paper {
      display: block;
      page: plan;
      background: #fff;
      color: #000;
      font-variant-numeric: tabular-nums;
      -webkit-print-color-adjust: exact;
      print-color-adjust: exact;
    }
    header {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      margin-bottom: 5mm;
    }
    h2 {
      font-size: 26pt;
      font-weight: 700;
      letter-spacing: -0.02em;
    }
    p {
      font-size: 18pt;
    }
    table {
      width: 100%;
      table-layout: fixed;
      border-collapse: collapse;
    }
    tr {
      break-inside: avoid;
    }
    :is(td, th) {
      border: 0.4mm solid #000;
      padding: 0 1mm;
      height: 15mm;
      font-size: 14pt;
      text-align: center;
    }
    thead :is(td, th) {
      height: 12mm;
    }
    thead td {
      width: 46mm;
      border: 0;
    }
    tbody th {
      padding-left: 2mm;
      font-size: 15pt;
      line-height: 1.1;
      text-align: left;
    }
    tbody tr:nth-child(even) :is(td, th) {
      background: #eee;
    }
    td b {
      display: block;
      white-space: nowrap;
    }
    small {
      display: block;
      font-size: 8pt;
      font-weight: 400;
    }
    .open :is(td, th) {
      border-style: dashed;
    }
    .many :is(td, th) {
      height: 10.5mm;
      font-size: 13pt;
    }
    footer {
      margin-top: 4mm;
      font-size: 10pt;
    }
  }
</style>
