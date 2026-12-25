<script lang="ts">
  // What a prepared step would do, in the words of the app. A name stands
  // where the step has a number, and nothing technical shows.
  import { data, money, t, type CardProps } from "@cell/app";
  import { api } from "../api.ts";
  import { clock, contracts, hours, kind, longDay, papers, span, week, weekLetters } from "../words.ts";
  let { p, input }: CardProps = $props();
  // What goes out with the yes, and what is missing: the same words their own assistant reads to them.
  const goes = data(() => api.readCard({ id: p.id }).then((r) => r.text).catch(() => ""), ["proposal"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const name = (id: string) => staff.value?.people.find((p) => p.id === id)?.name ?? "";
  type V = any;
  const say: Record<string, [string, (v: V) => string]> = {
    person: [t("Wer", "Who"), (v) => name(v)],
    name: [t("Name", "Name"), String],
    people: [t("Wen", "Whom"), (v) => v.map(name).join(", ")],
    kind: [t("Was", "What"), (v) => (contracts[v] ? t(contracts[v]!.de, contracts[v]!.en) : papers[v] ? t(papers[v]!.de, papers[v]!.en) : kind(v))],
    title: [t("Aufgabe", "Title"), String],
    team: [t("Team", "Team"), String],
    lead: [t("Leitung", "Lead"), (v) => name(v)],
    standIn: [t("Vertretung", "Stand-in"), (v) => name(v)],
    teams: [t("Teams", "Teams"), (v) => v.join(", ")],
    start: [t("Erster Tag", "First day"), longDay],
    since: [t("Ab", "From"), longDay],
    until: [t("Bis", "Until"), longDay],
    trialTo: [t("Probezeit bis", "Trial until"), longDay],
    day: [t("Tag", "Day"), longDay],
    first: [t("Wann", "When"), (v) => span(v, input.last)],
    arrives: [t("Kündigung kommt an", "Notice arrives"), longDay],
    hours: [t("Stunden in der Woche", "Hours a week"), (v) => String(v).replace(".", t(",", "."))],
    week: [t("Woche", "Week"), (v) => week.flatMap((d, i) => (v[d] ? [`${weekLetters[i]} ${hours(v[d])}`] : [])).join(", ")],
    days: [t("Tage in der Woche", "Days a week"), (v) => (typeof v === "number" ? String(v) : "")],
    leave: [t("Urlaub im Jahr", "Leave a year"), (v) => `${v} ${t("Tage", "days")}`],
    pay: [t("Gehalt", "Pay"), (v) => `${money(v)} ${input.payPer === "hour" ? t("je Stunde", "an hour") : t("im Monat", "a month")}`],
    cents: [t("Betrag", "Amount"), (v) => money(v)],
    minutes: [t("Zeit", "Time"), hours],
    work: [t("Gearbeitet", "Worked"), (v) => v.map((s: { from: number; to: number }) => `${clock(s.from)} ${t("bis", "to")} ${clock(s.to)}`).join(", ")],
    break: [t("Pause", "Break"), (v) => `${v} ${t("Minuten", "minutes")}`],
    yes: [t("Antwort", "Answer"), (v) => (v ? t("Ja", "Yes") : t("Nein", "No"))],
    answer: [t("Dazu", "With it"), String],
    note: [t("Notiz", "Note"), String],
    why: [t("Grund", "Reason"), String],
    place: [t("Ort", "Place"), String],
    needs: [t("Das ist wichtig", "What matters"), (v) => v.join("\n")],
    words: ["", String],
    doctorTo: [t("Krankgeschrieben bis", "Signed off until"), longDay],
    ownMail: [t("Private Adresse", "Private address"), String],
    iban: ["IBAN", (v) => String(v).replace(/\s/g, "").replace(/(.{4})(?=.)/g, "$1 ")],
    phone: [t("Telefon", "Phone"), String],
    street: [t("Straße", "Street"), String],
    town: [t("Ort", "Town"), String],
    born: [t("Geboren", "Born"), longDay],
  };
  const all = $derived(
    Object.entries(say)
      .filter(([k]) => !(k === "words" && goes.value) && input[k] !== undefined && input[k] !== null && input[k] !== "" && !(Array.isArray(input[k]) && !input[k].length))
      .map(([k, [label, f]]) => [k, label, f(input[k])] as const)
      .filter(([, , v]) => v),
  );
</script>

{#if all.length}
  <dl>{#each all as [k, label, v] (k)}{#if label}<dt>{label}</dt>{/if}<dd class:whole={!label}>{v}</dd>{/each}</dl>
{/if}
{#if goes.value}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -- it scrolls, so the keyboard has to reach it -->
  <div class="goes" tabindex="0" role="region" aria-label={t("Was hinausgeht", "What goes out")}>{goes.value}</div>
{/if}

<style>
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 7px 18px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  dt {
    color: var(--t2);
  }
  dd {
    overflow-wrap: anywhere;
    white-space: pre-line;
  }
  .goes {
    max-height: 300px;
    overflow: auto;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
    line-height: 1.5;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  dl + .goes {
    margin-top: 8px;
  }
  .whole {
    grid-column: 1 / -1;
    max-height: 240px;
    overflow: auto;
    line-height: 1.5;
  }
</style>
