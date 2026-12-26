<script lang="ts">
  // What a team needs, set once: kinds of shifts, how many people on which
  // weekday, and the few days that are different.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Need, type Needs as N } from "../api.ts";
  import { times } from "../plan.ts";
  import { add, dayName, field, holiday, iso, longDay, minutes } from "../words.ts";
  import Needs from "./Needs.svelte";
  let { needs, onclose, ondone }: { needs: N; onclose: () => void; ondone: () => void } = $props();
  const today = iso(new Date());
  // svelte-ignore state_referenced_locally
  let all = $state(structuredClone(needs.needs) as Need[]);
  const free = data(() => api.listAway({ from: today, to: add(today, 55) }), []);
  let more = $state<string[]>([]), other = $state("");
  const single = $derived([...new Set([...all.flatMap((n) => Object.keys(n.days ?? {})), ...more])].filter((d) => d >= today).sort());
  const near = $derived((free.value?.holidays ?? []).filter((h) => !single.includes(h.day)));
  const usual = (n: Need, day: string) => (free.value?.holidays.some((h) => h.day === day) ? 0 : n.week[new Date(day + "T12:00:00Z").getUTCDay()]!);
  const step = (n: Need, day: string, by: number) => (n.days = { ...n.days, [day]: Math.max(0, (n.days?.[day] ?? usual(n, day)) + by) });
  const forget = (day: string) => {
    more = more.filter((d) => d !== day);
    for (const n of all) if (n.days) delete n.days[day];
  };
  const time = (n: Need, k: "from" | "to", v: string) => {
    const m = minutes(v);
    if (Number.isNaN(m)) return;
    n[k] = m;
    n.to = (n.to % 1440) + (n.to % 1440 <= n.from ? 1440 : 0);
    n.break = undefined; // as the law asks for at the new length
  };
  const fresh = () => all.push({ from: 480, to: 990, week: [0, 1, 1, 1, 1, 1, 0] });
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      await api.keepNeed({ team: needs.team, needs: $state.snapshot(all).filter((n) => n.week.some(Boolean) || Object.values(n.days ?? {}).some(Boolean)) });
      tell(t("Gemerkt. Der Plan richtet sich ab jetzt danach.", "Kept. The plan follows it from now on."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={t(`So viele braucht ${needs.team}`, `How many ${needs.team} needs`)} wide {onclose}>
  <div class="stack all">
    {#each all as n, i (n.id ?? i)}
      <section>
        <div class="top">
          <label><span class="t2">{t("Von", "From")}</span><input class="in" type="time" step="300" value={field(n.from)} onchange={(e) => time(n, "from", e.currentTarget.value)} /></label>
          <label><span class="t2">{t("bis", "to")}</span><input class="in" type="time" step="300" value={field(n.to % 1440)} onchange={(e) => time(n, "to", e.currentTarget.value)} /></label>
          <select class="in" bind:value={() => n.skill ?? "", (v) => (n.skill = v || undefined)} aria-label={t("Wer kann das?", "Who can do it?")}><option value="">{t("kann jeder machen", "everybody can do it")}</option>{#each [...new Set([...needs.can, ...(n.skill ? [n.skill] : [])])] as c (c)}<option value={c}>{t("nur ", "only ")}{c}</option>{/each}</select>
          <button class="b q round" aria-label={t(`Schicht ${times(n)} weg`, `Remove the shift ${times(n)}`)} onclick={() => all.splice(i, 1)}><Icon name="x" size={13} /></button>
        </div>
        <Needs needs={[n]} edit={(x, d, by) => (x.week[d] = Math.max(0, x.week[d]! + by))} />
      </section>
    {/each}
    <button class="b l start" onclick={fresh}><Icon name="plus" size={14} />{t("Noch eine Schicht", "Another shift")}</button>

    <section>
      <h3>{t("Tage, an denen es anders ist", "Days that are different")}</h3>
      <p class="says small">{t("An Feiertagen plane ich niemanden ein, außer hier steht eine Zahl.", "On public holidays I plan nobody, unless a number stands here.")}</p>
      {#each single as d (d)}
        <div class="day">
          <p><b>{dayName(d, "short")}, {longDay(d)}</b><button class="b q round" aria-label={t(`${longDay(d)} wie sonst`, `${longDay(d)} as usual`)} onclick={() => forget(d)}><Icon name="x" size={12} /></button></p>
          {#each all as n, i (n.id ?? i)}
            {@const v = n.days?.[d] ?? usual(n, d)}
            <div class="one"><span>{times(n)}{n.skill ? `, ${n.skill}` : ""}</span><button class="b round" disabled={!v} aria-label={t("Einer weniger", "One less")} onclick={() => step(n, d, -1)}><i></i></button><b>{v}</b><button class="b round" aria-label={t("Einer mehr", "One more")} onclick={() => step(n, d, 1)}><Icon name="plus" size={12} /></button></div>
          {/each}
        </div>
      {/each}
      <div class="acts">
        {#each near as h (h.day)}<button class="chip" onclick={() => (more = [...more, h.day])}>{holiday(h.name)}</button>{/each}
        <input class="in date" type="date" min={today} bind:value={other} aria-label={t("Ein anderer Tag", "Another day")} onchange={() => other >= today && ((more = [...more, other]), (other = ""))} />
      </div>
    </section>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now} onclick={save}>{t("Ab jetzt so planen", "Plan like this from now on")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .all {
    gap: var(--s5);
  }
  section {
    display: grid;
    gap: 12px;
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .top label {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .top input {
    width: 8.25rem;
  }
  .top select {
    flex: 1 1 9.375rem;
    width: auto;
  }
  h3 {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .start {
    justify-self: start;
  }
  .day {
    display: grid;
    gap: 6px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .day p,
  .one {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .day p {
    justify-content: space-between;
  }
  .one span {
    flex: 1;
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  .one b {
    min-width: 20px;
    text-align: center;
  }
  .one i {
    width: 10px;
    height: 1.5px;
    background: currentColor;
  }
  .date {
    width: 10rem;
  }
</style>
