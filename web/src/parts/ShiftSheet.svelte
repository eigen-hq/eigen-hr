<script lang="ts">
  // One shift: who has it and why, who else could, and for an open one whom
  // to ask. Without a shift it is a new one.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first, Said, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type Plan, type Shift } from "../api.ts";
  import { change, list, times, type Ask } from "../plan.ts";
  import { count, dayName, field, hours, iso, longDay, minutes } from "../words.ts";
  import DayBar, { axis } from "./DayBar.svelte";
  let { plan, shift, day: on = "", person: whom = "", onplan, onclose }: { plan: Plan; shift?: Shift; day?: string; person?: string; onplan: (p: Plan) => void; onclose: () => void } = $props();
  const today = iso(new Date());
  const out = $derived(plan.state === "out");
  const past = $derived(!!shift && shift.day < today);
  /** The hours this team works, the most usual first. */
  const usual = $derived([...Map.groupBy(plan.shifts, (s) => `${s.from} ${s.to} ${s.break}`).values()].sort((a, b) => b.length - a.length).slice(0, 4).map((l) => l[0]!));
  // svelte-ignore state_referenced_locally
  const start = shift ?? usual[0] ?? { from: 480, to: 990, break: 30 };
  // svelte-ignore state_referenced_locally
  const f = $state({ day: shift?.day ?? on, from: field(start.from), to: field(start.to % 1440), break: start.break, person: whom });
  // svelte-ignore state_referenced_locally
  const said = shift ? undefined : new Said(f, reads("shift", `week/${plan.days[0]?.day}`), { show: { from: field, to: (n: number) => field(n % 1440) } });
  const a = $derived(minutes(f.from)), b = $derived(minutes(f.to) <= a ? minutes(f.to) + 1440 : minutes(f.to));
  const changed = $derived(!!shift && (f.day !== shift.day || a !== shift.from || b !== shift.to || f.break !== shift.break));
  const cover = data(async () => (shift && !past ? api.findCover({ shift: shift.id }) : undefined), ["x_asks", "shifts"]);
  const can = $derived(cover.value?.people.filter((p) => p.can) ?? []), rest = $derived(cover.value?.people.filter((p) => !p.can) ?? []);
  const asking = $derived(!!shift && !shift.person && out);
  let marked = $state.raw<string[]>();
  const ask = $derived(marked ?? cover.value?.ask ?? []);
  const doing = new Doing();
  let no = $state.raw<Ask>();
  const run = (f: (anyway?: boolean) => Promise<Plan>, says: string) =>
    doing.do(async () => {
      const set = (p: Plan) => (onplan(p), tell(says, { undo: true }), onclose());
      no = await change(f, set);
    }, true);
  const add = async (form: HTMLFormElement) => {
    if (!said || !(await said.ready(form)) || !(b > a)) return;
    await run((anyway) => api.addShift({ team: plan.team, day: f.day, from: a, to: b, person: f.person || undefined, anyway }), t("Steht im Plan.", "It is in the plan."));
  };
  const give = (id: string, name: string, more: { from?: number; to?: number; fill?: string } = {}) => run((anyway) => api.moveShift({ shift: shift!.id, person: id, ...more, anyway }), t(`${first(name)} hat die Schicht.`, `${first(name)} has the shift.`));
  const send = () =>
    doing.do(async () => {
      onplan(await api.askForCover({ shifts: [shift!.id], people: ask }));
      tell(t("Gefragt. Sobald jemand zusagt, steht es im Plan.", "Asked. As soon as somebody says yes, the plan has it."));
      onclose();
    }, true);
  const has = (id: string) => plan.shifts.some((s) => s.person === id && s.day === shift?.day);
  const names = $derived(list(can.filter((p) => ask.includes(p.id)).map((p) => p.name)));
</script>

{#snippet when()}
  <label class="field"><span>{t("Tag", "Day")}</span><select bind:value={f.day} required>{#each plan.days.filter((d) => d.day >= today) as d (d.day)}<option value={d.day}>{dayName(d.day)}, {longDay(d.day)}</option>{/each}</select></label>
  <div class="pair two">
    <label class="field"><span>{t("Von", "From")}</span><input type="time" step="300" bind:value={f.from} required /></label>
    <label class="field"><span>{t("Bis", "To")}</span><input type="time" step="300" bind:value={f.to} required /></label>
  </div>
{/snippet}

<Sheet title={shift ? `${dayName(shift.day)}, ${longDay(shift.day)}` : t("Eine Schicht dazu", "One more shift")} {onclose}>
  <form class="stack" id="shift" novalidate onsubmit={(e) => (e.preventDefault(), add(e.currentTarget))}>
    {#if shift}
      <div class="top">
        <p class="t-num">{times(shift)}</p>
        <p class="t2">{[hours(b - a - f.break), shift.skill].filter(Boolean).join(", ")}</p>
      </div>
      <DayBar work={[shift]} range={axis([shift], [360, 1080])} idea={!shift.person} height={12} ticks />
      <div class="now">
        {#if shift.person}<Avatar name={shift.name ?? "?"} size={36} />{:else}<span class="who"><Icon name="user" size={16} /></span>{/if}
        <p><b>{shift.name ?? t("Noch offen", "Still open")}</b>{#if shift.why}<span>{shift.why}</span>{/if}</p>
      </div>
    {:else}
      <Say said={said!} hint={t("Dienstag 8 bis 12 Uhr, Tom", "Tuesday 8 to 12, Tom")} />
      {#if usual.length > 1}<div class="acts">{#each usual as u (times(u))}<button type="button" class="chip" class:sel={a === u.from && b === u.to} aria-pressed={a === u.from && b === u.to} onclick={() => ((f.from = field(u.from)), (f.to = field(u.to % 1440)), (f.break = u.break))}>{times(u)}</button>{/each}</div>{/if}
      {@render when()}
      <label class="field"><span>{t("Wer", "Who")}</span><select bind:value={f.person}><option value="">{out ? t("Noch offen, ich frage später", "Still open, I will ask later") : t("Such jemanden aus", "Find somebody")}</option>{#each plan.people as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    {/if}

    {#if no}
      <Fault fault={no.fault} small>{#if no.anyway}<button type="button" class="b" disabled={doing.now} onclick={() => doing.do(no!.anyway!, true)}>{t("Trotzdem eintragen", "Enter it anyway")}</button>{/if}</Fault>
    {:else if doing.fault}<Fault fault={doing.fault} small />{/if}

    {#if shift && !past}
      {#if cover.fault}<Fault fault={cover.fault} small again={cover.again} />
      {:else if !cover.value}<div class="wait"></div>
      {:else}
        {#if can.length}
          <section>
            <h3>{asking ? t("Wer kann, wer am besten passt zuerst", "Who can, who fits best first") : shift.person ? t("Lieber jemand anderes?", "Rather somebody else?") : t("Wer kann", "Who can")}</h3>
            <div class="rows">
              {#each can as p (p.id)}
                {#if asking}
                  <label class="row"><Avatar name={p.name} size={32} /><span class="mid"><b>{p.name}</b><small>{p.says}</small></span><input type="checkbox" checked={p.asked || ask.includes(p.id)} disabled={p.asked} onchange={(e) => (marked = e.currentTarget.checked ? [...ask, p.id] : ask.filter((x) => x !== p.id))} /></label>
                {:else}
                  <button type="button" class="row" disabled={doing.now} onclick={() => give(p.id, p.name)}><Avatar name={p.name} size={32} /><span class="mid"><b>{p.name}</b><small>{p.says}</small></span><Icon name="arrow" size={13} /></button>
                {/if}
              {/each}
            </div>
          </section>
        {/if}
        {#if cover.value.swap}
          {@const s = cover.value.swap}
          <section>
            <h3>{t("Über Eck geht es", "It works in two steps")}</h3>
            <div class="rows"><button type="button" class="row" disabled={doing.now} onclick={() => give(s.person, s.name, { fill: s.fill })}><Avatar name={s.name} size={32} /><span class="mid"><b>{s.name}{s.fillName ? t(` und ${s.fillName}`, ` and ${s.fillName}`) : ""}</b><small>{s.says}</small></span><Icon name="arrow" size={13} /></button></div>
          </section>
        {/if}
        {#if rest.length}
          <details open={!can.length && !shift.person}>
            <summary>{can.length || shift.person ? t("Bei wem etwas dagegen spricht", "Where something speaks against it") : t("Bei allen spricht etwas dagegen", "Something speaks against everybody")}</summary>
            <div class="rows">
              {#each rest as p (p.id)}
                {@const swap = !!shift.person && has(p.id)}
                <button type="button" class="row" disabled={doing.now} onclick={() => give(p.id, p.name, p.to ? { from: p.from ?? 0, to: p.to } : {})}><Avatar name={p.name} size={32} /><span class="mid"><b>{p.name}</b><small>{p.says}</small></span>{#if swap}<span class="tag">{t("Tauschen", "Swap")}</span>{:else if p.to}<span class="tag">{times({ from: p.from ?? 0, to: p.to })}</span>{/if}</button>
              {/each}
            </div>
          </details>
        {/if}
      {/if}
      <details>
        <summary>{t("Andere Zeit oder anderer Tag", "Another time or day")}</summary>
        <div class="stack time">
          {@render when()}
          <button type="button" class="b l" disabled={!changed || doing.now || !(b > a)} onclick={() => run((anyway) => api.moveShift({ shift: shift!.id, day: f.day, from: a, to: b, anyway }), t("Geändert.", "Changed."))}>{t("Schicht so ändern", "Change the shift")}</button>
        </div>
      </details>
    {:else if past}<p class="says">{t("Dieser Tag ist vorbei. Gezählt wird, was als Arbeitszeit bestätigt ist.", "This day is over. What counts is the working time confirmed.")}</p>{/if}
  </form>
  {#snippet foot()}
    {#if !shift}
      <button class="b p l" form="shift" disabled={doing.now}>{t("In den Plan", "Into the plan")}</button>
      <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
    {:else if !past}
      {#if asking && ask.length}<button class="b p l" disabled={doing.now} onclick={send}>{ask.length > 3 ? t(`${count(ask.length, { de: "Mensch", en: "person" }, { de: "Menschen", en: "people" })} fragen`, `Ask ${ask.length} people`) : t(`${names} fragen`, `Ask ${names}`)}</button>{/if}
      {#if asking && ask.length === 1}<button class="b l" disabled={doing.now} onclick={() => give(ask[0]!, can.find((p) => p.id === ask[0])?.name ?? "")}>{t(`${names} eintragen`, `Enter ${names}`)}</button>{/if}
      {#if shift.person}<button class="b l" disabled={doing.now} onclick={() => run(() => api.moveShift({ shift: shift!.id, open: true }), t("Die Schicht ist offen.", "The shift is open."))}>{t(`${first(shift.name ?? "")} herausnehmen`, `Take ${first(shift.name ?? "")} out`)}</button>{/if}
      <button class="b l" class:q={!!shift.person || ask.length > 0} disabled={doing.now} onclick={() => run(() => api.dropShift({ shift: shift!.id }), t("Gestrichen.", "Taken out."))}>{t("Schicht streichen", "Drop the shift")}</button>
    {/if}
  {/snippet}
</Sheet>

<style>
  .top {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
  }
  .now {
    display: flex;
    gap: 12px;
  }
  .now p {
    display: grid;
    align-content: center;
    gap: 2px;
    line-height: 1.45;
  }
  .now span,
  .t2 {
    color: var(--t2);
  }
  .who {
    display: grid;
    place-items: center;
    flex: none;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .now .who {
    color: var(--ink);
  }
  h3,
  h3 {
    margin-bottom: 4px;
  }
  summary {
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .mid {
    display: grid;
  }
  .mid b {
    font-weight: 500;
  }
  small {
    color: var(--t2);
    font-size: var(--t-cap);
    line-height: 1.4;
  }
  .row input {
    width: 20px;
    height: 20px;
    accent-color: var(--ink);
  }
  label.row {
    cursor: pointer;
  }
  .wait {
    height: 120px;
  }
  .time {
    margin-top: 8px;
  }
  .time .b {
    justify-self: start;
  }
  .two {
    grid-template-columns: 1fr 1fr;
  }
  .sel {
    background: var(--ink) !important;
    color: var(--bg-page);
  }
</style>
