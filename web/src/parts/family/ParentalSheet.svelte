<script lang="ts">
  // Parental leave: from when to when, in up to three parts. It is a right,
  // so nobody is asked; the app says what holds and when one is back.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Kid, type ParentalLook, type Span } from "../../api.ts";
  import { add, addMonths, iso, longDay } from "../../words.ts";
  import Road from "./Road.svelte";
  let { person, name = "", child, had = [], onclose, ondone }: { person?: string; name?: string; child?: Kid; had?: Span[]; onclose: () => void; ondone: () => void } = $props();
  const today = iso(new Date());
  let born = $state("");
  const birth = $derived(born || child?.born || child?.due || "");
  // Right after the protection or the birth; for a child that is here already, seven weeks on.
  const start = () => {
    const at = had.length ? add(had.at(-1)!.to, 1) : (child?.parentalAt ?? birth);
    return at < today ? add(today, 50) : at;
  };
  const year = (n: number) => add(addMonths(birth, 12 * n), -1);
  // svelte-ignore state_referenced_locally
  let parts = $state<Span[]>(birth ? [{ from: start(), to: child?.role === "parent" && !child.born ? add(addMonths(birth, 2), -1) : "" }] : []);
  // svelte-ignore state_referenced_locally
  if (parts[0] && !parts[0].to) parts[0].to = [1, 2, 3, 8].map(year).find((d) => d > add(parts[0]!.from, 27))!;
  const known = (d: string) => born = d;
  $effect(() => {
    if (born && !parts.length) parts = [{ from: start(), to: add(addMonths(start(), 2), -1) }];
  });
  const lengths = $derived(birth ? [...(child?.role === "parent" && !child.born ? [{ to: add(addMonths(birth, 2), -1), says: t("Zwei Monate", "Two months") }] : []), ...[1, 2, 3].map((n) => ({ to: year(n), says: t(`Bis zum ${n}. Geburtstag`, `Until the ${["1st", "2nd", "3rd"][n - 1]} birthday`) }))].filter((x) => x.to > (parts[0]?.from ?? "")) : []);
  let seen = $state.raw<ParentalLook>(), n = 0;
  const doing = new Doing(), looking = new Doing();
  const ask = $derived({ person, born: born || undefined, sections: parts.filter((p) => p.from && p.to).map((p) => ({ ...p })) });
  $effect(() => {
    const q = ask;
    if (!q.sections.length) return void (seen = undefined);
    const mine = ++n;
    const wait = setTimeout(() => api.lookAtParentalLeave(q).then(
      (v) => mine === n && ((seen = v), (looking.fault = undefined)),
      (e) => mine === n && ((seen = undefined), (looking.fault = e)),
    ), 150);
    return () => clearTimeout(wait);
  });
  const late = $derived(seen?.sections.find((s) => s.holds > s.from)), fourth = $derived(seen?.sections.some((s) => s.asks));
  const save = () =>
    doing.do(async () => {
      await api.takeParentalLeave(ask);
      tell(late || fourth ? t("Eingetragen, und für den Rest ist gefragt.", "Entered, and the rest is asked for.") : name ? t("Eingetragen. Die Bescheinigung ist fertig.", "Entered. The certificate is ready.") : t("Steht. Genießt die Zeit zusammen.", "Done. Enjoy the time together."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={name ? t(`Elternzeit für ${name}`, `Parental leave for ${name}`) : t("Zeit für dein Kind", "Time for your child")} {onclose}>
  <div class="stack">
    {#if !child}<label class="field"><span>{t("Geburtstag des Kindes", "The child's birthday")}</span><input type="date" value={born} onchange={(e) => known(e.currentTarget.value)} max={today} min={addMonths(today, -96)} data-first /></label>{/if}
    {#if parts.length}
      <Road child={child ?? ({ born } as Kid)} parental={[...had, ...ask.sections]} back={seen?.back} />
      {#if parts.length === 1 && lengths.length}<div class="acts">{#each lengths as l (l.to)}<button type="button" class="chip" aria-pressed={parts[0]!.to === l.to} onclick={() => (parts[0]!.to = l.to)}>{l.says}</button>{/each}</div>{/if}
      {#each parts as p, i (i)}
        <div class="part">
          <label class="field"><span>{parts.length > 1 ? t(`${i + 1}. Abschnitt, vom`, `Part ${i + 1}, from`) : t("Vom", "From")}</span><input type="date" bind:value={p.from} min={birth} /></label>
          <label class="field"><span>{t("bis", "to")}</span><input type="date" bind:value={p.to} min={p.from} /></label>
          {#if i}<button type="button" class="b q round" aria-label={t(`${i + 1}. Abschnitt weg`, `Remove part ${i + 1}`)} onclick={() => (parts = parts.filter((_, j) => j !== i))}><Icon name="x" size={12} /></button>{/if}
        </div>
      {/each}
      {#if parts.length + had.length < 3}<button type="button" class="b q add" onclick={() => (parts = [...parts, { from: addMonths(parts.at(-1)!.to || today, 3), to: add(addMonths(parts.at(-1)!.to || today, 5), 0) }])}><Icon name="plus" size={13} />{t("Noch einen Abschnitt später", "Another part later")}</button>{/if}
    {/if}
    <div class="out" aria-live="polite">
      {#if looking.fault}<Fault fault={looking.fault} small />
      {:else if seen}
        <p class="t-title">{ask.sections.length > 1 ? t(`Ganz zurück ab dem ${longDay(seen.back!)}.`, `Back for good from ${longDay(seen.back!)} on.`) : t(`${name ? "Wieder da" : "Dein erster Tag zurück"}: ${longDay(seen.back!)}.`, `${name ? "Back" : "Your first day back"}: ${longDay(seen.back!)}.`)}</p>
        <p class="says">
          {#if late}{t(`Sicher ist die Zeit ab dem ${longDay(late.holds)}, denn eigentlich braucht es ${late.from >= addMonths(birth, 36) ? "dreizehn" : "sieben"} Wochen Vorlauf. Für die Tage davor frage ich.`, `The time is certain from ${longDay(late.holds)} on, as it takes ${late.from >= addMonths(birth, 36) ? "thirteen" : "seven"} weeks of notice. I ask for the days before.`)}
          {:else if fourth}{t("Drei Abschnitte sind dein Recht. Für den vierten frage ich.", "Three parts are your right. I ask for the fourth.")}
          {:else}{t("Das ist ein Recht, niemand muss zustimmen.", "This is a right, nobody has to agree.")}{/if}
          {t("In der Zeit gibt es kein Gehalt. Das Elterngeld beantragst du bei der Elterngeldstelle, die Bescheinigung dafür kommt von hier.", "There is no pay in that time. You apply for the parental allowance yourself, the certificate for it comes from here.")}
        </p>
        {#each seen.says as s (s)}<p class="says">{s}</p>{/each}
        {#if seen.binds}<p class="says small">{t(`Bis zum ${longDay(seen.binds)} legst du dich damit fest. Was danach kommt, kannst du später sagen.`, `Until ${longDay(seen.binds)} this binds you. What comes after you can say later.`)}</p>{/if}
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!seen || doing.now} onclick={save}>{late || fourth ? t("Eintragen und fragen", "Enter and ask") : t("Elternzeit nehmen", "Take parental leave")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .part {
    display: flex;
    align-items: end;
    gap: 8px;
  }
  .part .field {
    flex: 1 1 0;
  }
  .part input {
    min-width: 0;
    padding-inline: 12px;
  }
  .add {
    justify-self: start;
  }
  .out {
    display: grid;
    gap: 10px;
    min-height: 120px;
    align-content: start;
  }
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
</style>
