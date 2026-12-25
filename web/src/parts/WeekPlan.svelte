<script lang="ts">
  // A team's week as a picture: who works when, a line per person, and what
  // nobody works yet above them all. On a phone one day after the other.
  import Icon from "@cell/ui/Icon.svelte";
  import { first, t, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import { tick } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import { api, type Plan, type PlanPerson, type Shift } from "../api.ts";
  import { cannotOn, list, short, soon, times, upper } from "../plan.ts";
  import { dayName, holiday, iso, longDay, weekday } from "../words.ts";
  import DayBar, { axis } from "./DayBar.svelte";
  type To = { person?: string; open?: boolean; day: string };
  let { plan, me, onpick, onperson, onadd, onmove }: { plan: Plan; me: Me; onpick?: (s: Shift) => void; onperson?: (p: PlanPerson) => void; onadd?: (day: string, person?: string) => void; onmove?: (s: Shift, to: To) => Promise<unknown> } = $props();
  const today = iso(new Date());
  const small = new MediaQuery("max-width: 760px");
  const range = $derived(axis(plan.shifts, [360, 1080]));
  const of = $derived(Map.groupBy(plan.shifts, (s) => `${s.person ?? ""} ${s.day}`));
  const at = (person: string, day: string) => of.get(`${person} ${day}`) ?? [];
  const open = $derived(plan.shifts.filter((s) => !s.person));
  const gone = $derived(new Set(plan.people.flatMap((p) => p.away.map((d) => `${p.id} ${d}`))));
  const share = (p: PlanPerson) => Math.min(1, (p.planned ?? 0) / Math.max(1, p.due ?? 0));
  const may = (day: string) => !!onmove && day >= today;

  // One shift in the hand: who may not have it steps back.
  let held = $state.raw<Shift>(), over = $state(""), cannot = $state.raw(new Set<string>());
  async function take(e: DragEvent, s: Shift) {
    e.dataTransfer!.effectAllowed = "move";
    e.dataTransfer!.setData("text/plain", times(s));
    cannot = new Set();
    held = s;
    const c = await api.findCover({ shift: s.id }).catch(() => undefined);
    if (held === s && c) cannot = new Set(c.people.filter((p) => !p.can && !at(p.id, s.day).length).map((p) => p.id));
  }
  const lets = (e: DragEvent, key: string, day: string) => held && day >= today && (e.preventDefault(), (over = key));
  function drop(e: DragEvent, person: string, day: string) {
    e.preventDefault();
    const s = held;
    held = undefined;
    over = "";
    if (s && (s.person !== (person || undefined) || s.day !== day)) void onmove?.(s, person ? { person, day } : { open: true, day });
  }
  /** Alt and an arrow: up and down to somebody else, left and right to another day. */
  async function keys(e: KeyboardEvent, s: Shift) {
    if (!e.altKey || !onmove || !e.key.startsWith("Arrow")) return;
    e.preventDefault();
    const i = plan.people.findIndex((p) => p.id === s.person), j = plan.days.findIndex((d) => d.day === s.day);
    const p = e.key === "ArrowUp" ? plan.people[i - 1] : e.key === "ArrowDown" ? plan.people[i + 1] : plan.people[i];
    const d = e.key === "ArrowLeft" ? plan.days[j - 1] : e.key === "ArrowRight" ? plan.days[j + 1] : plan.days[j];
    if (!d || d.day < today || (!p && i >= 0 && e.key !== "ArrowUp")) return;
    await onmove(s, p ? { person: p.id, day: d.day } : { open: true, day: d.day });
    await tick();
    document.querySelector<HTMLElement>(`[data-at="${p?.id ?? ""} ${d.day}"] button.s`)?.focus();
  }

  let picked = $state("");
  const day = $derived(plan.days.some((d) => d.day === picked) ? picked : plan.days.some((d) => d.day === today) ? today : (open[0]?.day ?? plan.days.find((d) => !d.closed)?.day ?? plan.monday));
  const here = $derived(plan.shifts.filter((s) => s.day === day).sort((a, b) => +!!a.person - +!!b.person || a.from - b.from));
  const named = (s: Shift) => (s.person === me.more.id ? t("Du", "You") : (s.name ?? t("Noch offen", "Still open")));
  /** The word under the bar: what is still to happen with this shift. */
  const mark = (s: Shift) => (s.offered ? t("angeboten", "offered") : s.person ? "" : s.asked ? t(`${s.asked} gefragt`, `${s.asked} asked`) : (s.skill ?? t("offen", "open")));
  const says = (s: Shift) => `${named(s)}, ${dayName(s.day)} ${longDay(s.day)}, ${times(s)} ${mark(s)}`;
</script>

{#snippet block(s: Shift)}
  <button class="s" class:open={!s.person} class:offered={s.offered} class:own={s.person === me.more.id && !plan.lead} class:held={held === s} disabled={!onpick} aria-label={says(s)} title={s.why ?? ""} draggable={may(s.day)} ondragstart={(e) => take(e, s)} ondragend={() => ((held = undefined), (over = ""))} onkeydown={(e) => keys(e, s)} onclick={() => onpick?.(s)}>
    <b>{times(s)}</b>
    <DayBar work={[s]} {range} height={5} idea={!s.person} />
    {#if mark(s)}<small>{mark(s)}</small>{/if}
  </button>
{/snippet}

{#if small.current}
  <div class="strip" role="group" aria-label={t("Tag", "Day")}>
    {#each plan.days as d (d.day)}
      {@const gaps = open.some((s) => s.day === d.day && d.day >= today)}
      <button aria-pressed={d.day === day} class:rest={d.closed} aria-label="{dayName(d.day, 'short')} {+d.day.slice(8)}{gaps ? t(', noch jemand gesucht', ', somebody still needed') : ''}" onclick={() => (picked = d.day)}><small>{dayName(d.day, "short")}</small> <b>{+d.day.slice(8)}</b><i class:gaps></i></button>
    {/each}
  </div>
  <h2 class="dayname">{upper(soon(day).replace(/^(am|on) /, ""))}{#if plan.days.find((d) => d.day === day)?.holiday}<small>{holiday(plan.days.find((d) => d.day === day)?.holiday)}</small>{/if}</h2>
  <ul class="list">
    {#each here as s (s.id)}
      <li>
        <button class="row" class:gap={!s.person} disabled={!onpick} onclick={() => onpick?.(s)}>
          {#if s.person}<Avatar name={s.name ?? "?"} size={36} />{:else}<span class="who"><Icon name="user" size={16} /></span>{/if}
          <span class="mid"><span class="line"><b>{named(s)}</b><span>{times(s)}</span></span><DayBar work={[s]} {range} height={8} idea={!s.person} />{#if s.offered || s.skill}<small>{s.offered ? t("angeboten", "offered") : s.skill}</small>{/if}</span>
        </button>
      </li>
    {:else}<li class="mute">{t("Niemand eingeplant.", "Nobody is planned.")}</li>{/each}
  </ul>
  {#if plan.people.some((p) => p.away.includes(day))}<p class="small t2">{t("Nicht da: ", "Not here: ")}{list(plan.people.filter((p) => p.away.includes(day)).map((p) => p.name))}</p>{/if}
  {#if onadd && day >= today}<div class="acts"><button class="b l" onclick={() => onadd(day)}><Icon name="plus" size={14} />{t("Schicht dazu", "Add a shift")}</button></div>{/if}
{:else}
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <td></td>
          {#each plan.days as d (d.day)}<th scope="col" class:rest={d.closed} class:now={d.day === today}><span>{dayName(d.day, "short")} <b>{+d.day.slice(8)}.</b></span>{#if d.holiday}<small>{holiday(d.holiday)}</small>{/if}</th>{/each}
        </tr>
      </thead>
      <tbody>
        {#if open.length || held}
          <tr class="gaps">
            <th scope="row"><span class="who"><Icon name="user" size={14} /></span>{t("Noch offen", "Still open")}</th>
            {#each plan.days as d (d.day)}<td data-at=" {d.day}" class:over={over === " " + d.day} ondragover={(e) => lets(e, " " + d.day, d.day)} ondrop={(e) => drop(e, "", d.day)}>{#each at("", d.day) as s (s.id)}{@render block(s)}{/each}</td>{/each}
          </tr>
        {/if}
        {#each plan.people as p (p.id)}
          <tr class:cannot={held && cannot.has(p.id)}>
            <th scope="row">
              {#if onperson}
                <button class="name" onclick={() => onperson(p)}><Avatar name={p.name} size={28} /><span><span class="cut">{p.name}</span><small>{t(`${short(p.planned ?? 0)} von ${short(p.due ?? 0)} h`, `${short(p.planned ?? 0)} of ${short(p.due ?? 0)} h`)}</small><i><i style:width="{share(p) * 100}%"></i></i></span></button>
              {:else}<span class="name"><Avatar name={p.name} size={28} /><span class="cut" class:mine={p.id === me.more.id}>{p.id === me.more.id ? t("Du", "You") : p.name}</span></span>{/if}
            </th>
            {#each plan.days as d (d.day)}
              {@const key = `${p.id} ${d.day}`}
              <td data-at={key} class:rest={d.closed} class:now={d.day === today} class:over={over === key} ondragover={(e) => lets(e, key, d.day)} ondrop={(e) => drop(e, p.id, d.day)}>
                {#each at(p.id, d.day) as s (s.id)}{@render block(s)}
                {:else}
                  {@const no = cannotOn(p.cannot, weekday(d.day), d.day)}
                  {#if gone.has(key)}<span class="off">{t("nicht da", "away")}</span>
                  {:else}
                    {#if no}<span class="off">{no}</span>{/if}
                    {#if onadd && d.day >= today}<button class="add" tabindex="-1" aria-label={t(`${first(p.name)} am ${dayName(d.day)} eine Schicht geben`, `Give ${first(p.name)} a shift on ${dayName(d.day)}`)} onclick={() => onadd(d.day, p.id)}><Icon name="plus" size={14} /></button>{/if}
                  {/if}
                {/each}
              </td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .scroll {
    overflow-x: auto;
    margin: 0 -8px;
  }
  table {
    width: 100%;
    min-width: 53.75rem;
    table-layout: fixed;
    border-spacing: 0;
  }
  thead td {
    width: 11.75rem;
  }
  thead th {
    padding: 0 8px 12px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
    text-align: left;
    vertical-align: bottom;
  }
  thead th b {
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  thead .now span {
    text-decoration: underline;
    text-decoration-thickness: 2px;
    text-underline-offset: 5px;
  }
  thead .rest b {
    color: inherit;
    font-weight: 500;
  }
  thead small {
    display: block;
    line-height: 1.25;
    hyphens: auto;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  tbody th {
    padding: 0 8px 0 0;
    font-size: var(--t-sm);
    font-weight: 500;
    text-align: left;
  }
  tbody td {
    position: relative;
    height: 62px;
    padding: 3px;
    border-top: 1px solid var(--field);
    vertical-align: top;
  }
  tbody th {
    border-top: 1px solid var(--field);
  }
  .gaps :is(td, th) {
    border: 0;
    padding-bottom: 10px;
  }
  .gaps th {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 62px;
    padding-left: 8px;
  }
  td.rest {
    background: color-mix(in oklch, var(--ink) 3%, transparent);
  }
  .over {
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .cannot td {
    opacity: 0.35;
  }
  .who {
    display: grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .name {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 50px;
    padding: 6px 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    text-align: left;
    font-weight: 500;
  }
  button.name:hover {
    background: var(--tint-ink);
  }
  .name > span:last-child {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 2px;
  }
  .name small {
    font-variant-numeric: tabular-nums;
  }
  .name i {
    display: block;
    height: 3px;
    border-radius: 99px;
    background: var(--field);
  }
  .name i i {
    background: color-mix(in oklch, var(--ink) 55%, transparent);
  }
  .mine {
    font-weight: 700;
  }
  .s {
    display: grid;
    align-content: center;
    gap: 7px;
    width: 100%;
    min-height: 55px;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--field);
    color: var(--ink);
    text-align: left;
    opacity: 1;
    transition: background var(--d1) var(--ease);
  }
  .s + .s {
    margin-top: 3px;
  }
  .s b {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    letter-spacing: -0.01em;
    white-space: nowrap;
  }
  .s:not(:disabled):hover {
    background: var(--tint2);
  }
  .s[draggable="true"] {
    cursor: grab;
  }
  .s.open {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .s.offered {
    background: none;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 45%, transparent);
  }
  .s.own {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .held {
    opacity: 0.4;
  }
  .off {
    position: absolute;
    inset: 3px;
    display: grid;
    place-items: center;
    color: var(--mute);
    font-size: var(--t-cap);
    text-align: center;
  }
  .add {
    position: absolute;
    inset: 3px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    opacity: 0;
  }
  .add:is(:hover, :focus-visible) {
    background: var(--field);
    opacity: 1;
  }
  .off + .add:hover {
    background: var(--surface);
  }
  .strip {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 4px;
  }
  .strip button {
    display: grid;
    justify-items: center;
    gap: 2px;
    min-height: 60px;
    padding: 7px 0 6px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
  }
  .strip .rest b {
    color: var(--mute);
    font-weight: 500;
  }
  .strip [aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .strip [aria-pressed="true"] :is(small, b) {
    color: inherit;
  }
  .strip i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
  }
  .strip .gaps {
    background: currentColor;
  }
  .dayname {
    margin: 18px 0 8px;
    font-size: var(--t-title);
    font-weight: 600;
  }
  .dayname small {
    margin-left: 10px;
  }
  .list {
    display: grid;
    gap: 2px;
    margin: 0 -8px 12px;
  }
  .list .mute {
    padding: 8px;
  }
  .row {
    min-height: 60px;
    padding: 8px;
    color: var(--ink);
    opacity: 1;
  }
  .row.gap {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .row .who {
    width: 36px;
    height: 36px;
  }
  .mid {
    display: grid;
    gap: 7px;
  }
  .line {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    font-variant-numeric: tabular-nums;
  }
  .line b {
    font-weight: 600;
  }
  .acts {
    margin-top: 14px;
  }
</style>
