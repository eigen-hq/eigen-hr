<script lang="ts">
  // The company shuts: pick the days, see what it takes from each person, and
  // settle the few whose leave does not cover it before anyone says yes.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first as firstName, num, Said, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type ClosingLook } from "../api.ts";
  import { count, days, holiday, iso, add } from "../words.ts";
  import Pick from "./Pick.svelte";
  let { teams, onclose, ondone }: { teams: string[]; onclose: () => void; ondone: () => void } = $props();
  const f = $state({ first: "", last: "", name: "" });
  const said = new Said(f, reads("closing"));
  let only = $state.raw<string[]>([]), fill = $state.raw<Record<string, string>>({});
  let range = $state.raw<[string, string]>(), all = $state(false);
  const off = data(async () => (range ? api.listAway({ from: range[0], to: range[1] }) : undefined), ["absences", "freedays"]);
  const marks = $derived(Object.fromEntries((off.value?.holidays ?? []).map((h) => [h.day, { free: holiday(h.name) }])));
  const ask = $derived({ first: f.first, last: f.last || f.first, name: f.name.trim() || undefined, teams: only.length ? only : undefined, fill });
  let seen = $state.raw<ClosingLook>(), n = 0;
  const looking = new Doing(), doing = new Doing();
  $effect(() => {
    const q = ask;
    if (!q.first) return void (seen = undefined);
    const mine = ++n;
    const wait = setTimeout(async () => {
      try {
        const v = await api.lookAtClosing(q);
        if (mine === n) (seen = v), (looking.fault = undefined);
      } catch (e) {
        if (mine === n) (seen = undefined), (looking.fault = e as typeof looking.fault);
      }
    }, 150);
    return () => clearTimeout(wait);
  });
  const off_ = $derived(seen?.people.filter((p) => p.days) ?? []);
  const short = $derived(off_.filter((p) => p.short));
  const fine = $derived(off_.filter((p) => !p.short));
  const away = $derived(seen?.people.filter((p) => p.away).length ?? 0);
  const most = $derived(Math.max(...off_.map((p) => p.days + p.left), 1));
  const least = $derived(Math.min(...fine.map((p) => p.days))), top = $derived(Math.max(...fine.map((p) => p.days)));
  const flip = (x: string) => (only = only.includes(x) ? only.filter((y) => y !== x) : [...only, x]);
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form)) || !f.first) return;
      await api.keepClosing(ask);
      tell(t("Eingetragen. Alle bekommen eine Mail.", "Entered. Everyone gets a mail."));
      ondone();
      onclose();
    }, true);
  const ways: [string, string][] = [["comp", t("Überstunden", "Overtime")], ["unpaid", t("Unbezahlt", "Unpaid")], ["paid", t("Schenken", "A gift")]];
</script>

{#snippet row(p: ClosingLook["people"][number])}
  <li>
    <Avatar name={p.name} size={28} />
    <span class="mid"><b class="cut">{p.name}</b><i class="track" aria-hidden="true"><i class="cost" style:width="{((p.days - (p.short ?? 0)) / most) * 100}%"></i><i class="lack" style:width="{((p.short ?? 0) / most) * 100}%"></i><i class="rest" style:width="{(p.left / most) * 100}%"></i></i></span>
    <small>{p.short ? t(`${days(p.short)} zu wenig`, `${days(p.short)} short`) : t(`${days(p.days)}, dann noch ${num(p.left)}`, `${days(p.days)}, then ${num(p.left)} left`)}</small>
  </li>
{/snippet}

<Sheet title={t("Wann habt ihr zu?", "When are you closed?")} {onclose}>
  <form class="stack" id="shut" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
    <Say {said} hint={t("Zwischen Weihnachten und Neujahr", "Between Christmas and New Year")} />
    <Pick bind:first={f.first} bind:last={f.last} min={add(iso(new Date()), 1)} whole={false} {marks} onmonth={(a, b) => (range = [a, b])} />
    {#if teams.length > 1}
      <div class="acts" role="group" aria-label={t("Für wen?", "For whom?")}>
        <button type="button" class="chip" class:on={!only.length} aria-pressed={!only.length} onclick={() => (only = [])}>{t("Alle", "Everyone")}</button>
        {#each teams as x (x)}<button type="button" class="chip" class:on={only.includes(x)} aria-pressed={only.includes(x)} onclick={() => flip(x)}>{x}</button>{/each}
      </div>
    {/if}
    <label class="field"><span>{t("Wie nennt ihr es?", "What do you call it?")}</span><input bind:value={f.name} placeholder={t("Zum Beispiel Weihnachten", "Such as Christmas")} /></label>
    <div class="out" aria-live="polite">
      {#if looking.fault}<Fault fault={looking.fault} small />
      {:else if !f.first}<p class="mute">{t("Sag, wann ihr zu habt, oder tipp den ersten und den letzten Tag an. Feiertage und freie Tage kosten niemanden Urlaub.", "Say when you are closed, or press the first and the last day. Public holidays and free days cost nobody any leave.")}</p>
      {:else if seen}
        {#if !off_.length}<p class="t-title">{t("Da arbeitet ohnehin niemand.", "Nobody works then anyway.")}</p>
        {:else}
          <p class="t-title">{count(off_.length, { de: "Mensch hat", en: "person has" }, { de: "Menschen haben", en: "people have" })} {t("frei", "the time off")}{#if fine.length}<span class="t2">, {least === top ? days(top) : t(`${least} bis ${days(top)}`, `${least} to ${days(top)}`)} {t("Urlaub", "of leave")}</span>{/if}</p>
          {#if away}<p class="says small">{count(away, { de: "Mensch ist da schon weg, daran ändert sich nichts.", en: "person is away then already, nothing changes for them." }, { de: "Menschen sind da schon weg, daran ändert sich nichts.", en: "people are away then already, nothing changes for them." })}</p>{/if}
          {#if seen.much}<p class="says small warn"><Icon name="warn" size={14} />{t("Das ist mehr als drei Fünftel vom Jahresurlaub. So viel darf eine Firma nach den Gerichten nicht vorgeben.", "That is more than three fifths of the year's leave. Courts do not let a company fix that much.")}</p>
          {:else if seen.soon}<p class="says small warn"><Icon name="warn" size={14} />{t("Das ist in weniger als vier Wochen. Sprich vorher mit allen, die schon etwas anderes geplant haben.", "That is less than four weeks away. Talk to everyone who has other plans first.")}</p>{/if}
          {#if short.length}
            <div class="short">
              <b>{short.length === 1 ? t(`Bei ${firstName(short[0]!.name)} reicht der Urlaub nicht`, `${firstName(short[0]!.name)} does not have enough leave`) : t(`Bei ${short.length} reicht der Urlaub nicht`, `${short.length} do not have enough leave`)}</b>
              <ul>
                {#each short as p (p.person)}
                  {@render row(p)}
                  <li class="ways">
                    <div class="seg" role="radiogroup" aria-label={t(`Was gilt für die fehlenden Tage von ${p.name}?`, `What covers the missing days of ${p.name}?`)}>{#each ways as [k, w] (k)}<button type="button" role="radio" aria-checked={p.fill === k} onclick={() => (fill = { ...fill, [p.person]: k })}>{w}</button>{/each}</div>
                    <small>{p.fill === "comp" ? t("Geht vom Zeitkonto ab.", "Comes off the time account.") : p.fill === "paid" ? t("Die Firma bezahlt die Tage.", "The company pays the days.") : t("Ich frage nach. Ohne ein Ja bezahlt ihr die Tage.", "I ask. Without a yes you pay the days.")}</small>
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
          {#if fine.length}
            <details bind:open={all}><summary>{t("Was es alle kostet", "What it costs everyone")}</summary><ul>{#each fine as p (p.person)}{@render row(p)}{/each}</ul></details>
          {/if}
        {/if}
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  </form>
  {#snippet foot()}
    <button class="b p l" form="shut" disabled={doing.now || (!!seen && !off_.length)}>{t("Eintragen und allen schreiben", "Enter it and write to everyone")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .out {
    display: grid;
    gap: 12px;
    min-height: 88px;
    align-content: start;
  }
  ul {
    display: grid;
    gap: 10px;
    margin-top: 10px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .mid {
    display: grid;
    flex: 1;
    gap: 5px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  li small {
    flex: none;
    color: var(--t2);
    font-size: var(--t-cap);
    font-variant-numeric: tabular-nums;
  }
  .track {
    display: flex;
    gap: 2px;
    height: 8px;
  }
  .track i {
    height: 8px;
    border-radius: 99px;
  }
  .cost {
    background: var(--light);
  }
  .lack {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .rest {
    background: color-mix(in oklch, var(--ink) 12%, transparent);
  }
  .short {
    padding: 14px;
    border-radius: 14px;
    background: var(--field);
  }
  .ways {
    flex-wrap: wrap;
    padding-left: 40px;
  }
  .ways small {
    flex: 1 1 11.25rem;
  }
  .warn {
    display: flex;
    gap: 8px;
  }
  .warn > :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  @media (max-width: 32.5em) {
    .ways {
      padding-left: 0;
    }
  }
</style>
