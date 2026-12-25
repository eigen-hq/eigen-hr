<script lang="ts">
  // What the payroll office sent back: a small paper for everyone, the ones
  // that do not fit standing out, and one press that hands out the rest.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { data, day, Doing, first, go, list, t, tell, upload } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Slip, type Slips } from "../api.ts";
  import { monthName } from "../words.ts";
  import AskOffice from "./AskOffice.svelte";
  import SlipSheet from "./SlipSheet.svelte";
  let { month, all, sent = "", to = "", again }: { month: string; all: Slips; sent?: string; to?: string; again: () => void } = $props();

  // Taken in: files lie here until the password is there, if they want one.
  let ids = $state.raw<number[]>([]), password = $state(""), over = $state(false);
  const doing = new Doing(), handing = new Doing();
  const send = () =>
    doing.do(async () => {
      const out = await api.takePayslips({ month, files: ids, password: password || undefined });
      ids = [];
      password = "";
      if (!out.month.startsWith(month)) return tell(t(`Die Abrechnungen sind für ${monthName(out.month)}.`, `The payslips are for ${monthName(out.month)}.`)), go("/payroll/" + out.month.slice(0, 7));
      again();
    }, true);
  async function take(files?: FileList | null) {
    if (!files?.length || doing.now) return;
    const up = await doing.do(async () => {
      const l: number[] = [];
      for (const f of files) l.push((await upload(f)).id);
      return l;
    }, true);
    if (up) (ids = up), await send();
  }
  const locked = $derived(doing.fault?.code === "locked");
  const drags = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");

  const slips = $derived(all.slips), given = $derived(slips.filter((s) => s.given)), open = $derived(slips.filter((s) => !s.given));
  /** What was decided against what fits: held back, or handed out anyway. */
  let turned = $state<Record<string, boolean>>({});
  const goes = (s: Slip) => !s.given && !!s.person && all.ready.includes(s.id) !== !!turned[s.id];
  const going = $derived(open.filter(goes)), odd = $derived(open.filter((s) => s.doubts?.length)), fits = $derived(slips.length - odd.length);
  const print = $derived(given.filter((s) => s.print));
  let looks = $state<string>(), asks = $state.raw<{ person?: string; ask: string }>(), wide = $state(false);
  const one = $derived(slips.find((s) => s.id === looks));
  const hand = () =>
    handing.do(async () => {
      const n = await api.handOutPayslips({ month, slips: going.map((s) => s.id) });
      tell(n.people === 1 ? t("Eine Abrechnung ist verteilt.", "One payslip is handed out.") : t(`${n.people} Abrechnungen sind verteilt.`, `${n.people} payslips are handed out.`), { undo: true });
      turned = {};
      again();
    }, true);
  const m = $derived(monthName(all.month));
  const names = (l: { name?: string }[]) => list(l.map((x) => x.name ?? ""));
  const shown = $derived(wide || slips.length < 40 ? slips : slips.slice(0, 36));
  const before = data(async () => {
    if (slips.length || sent) return;
    const d = new Date(month + "-15T12:00:00Z");
    d.setUTCMonth(d.getUTCMonth() - 1);
    const l = await api.getPayslips({ month: d.toISOString().slice(0, 7) });
    return l.slips.some((s) => !s.given) ? l : undefined;
  }, ["payslips"]);
</script>

<svelte:window
  ondragentercapture={(e) => drags(e) && (e.stopPropagation(), (over = true))}
  ondragovercapture={(e) => drags(e) && (e.stopPropagation(), e.preventDefault())}
  ondragleavecapture={(e) => drags(e) && !e.relatedTarget && (over = false)}
  ondropcapture={(e) => drags(e) && (e.stopPropagation(), e.preventDefault(), (over = false), void take(e.dataTransfer?.files))}
/>

{#snippet choose(main: boolean, words: string)}
  <label class="b l file" class:p={main} class:off={doing.now}>{words}<input type="file" class="vh" accept=".pdf,application/pdf" multiple disabled={doing.now} onchange={(e) => (void take(e.currentTarget.files), (e.currentTarget.value = ""))} /></label>
{/snippet}
{#snippet trouble()}
  {#if locked}
    <form class="pw" onsubmit={(e) => (e.preventDefault(), void send())}>
      <p class="t-title">{doing.fault!.message}</p>
      <p class="says">{doing.fault!.detail} {doing.fault!.next}</p>
      <!-- svelte-ignore a11y_autofocus -->
      <div class="acts"><input class="in" type="password" autocomplete="off" autofocus bind:value={password} aria-label={t("Passwort der PDF", "Password of the PDF")} /><button class="b p l" disabled={!password}>{t("Öffnen", "Open")}</button></div>
    </form>
  {:else if doing.fault}<Fault fault={doing.fault} small />{/if}
{/snippet}

{#if !slips.length}
  <section class="card zone" class:over class:quiet={!sent}>
    <Mascot mood={doing.now ? "think" : over ? "wow" : "listen"} size={sent ? 56 : 40} />
    <div>
      <p class="t-title">{doing.now ? t("Ich lese und sortiere nach Menschen", "I am reading and sorting by person") : over ? t("Einfach loslassen", "Just let go") : sent ? t(`Die Abrechnungen für ${m} kommen als Nächstes`, `The payslips for ${m} come next`) : t("Sind die Abrechnungen da?", "Are the payslips here?")}</p>
      <p class="says">{doing.now ? t("Das dauert nur einen Moment.", "This only takes a moment.") : sent && to ? t(`${to} hat mit dem Monat einen Link bekommen und kann sie dort hochladen. Liegen sie schon bei dir, leg die PDF hier ab. Ich trenne sie nach Menschen und prüfe sie.`, `${to} got a link with the month and can upload them there. If you have them already, drop the PDF here. I split it by person and check it.`) : t("Leg die PDF vom Lohnbüro hier ab, eine für alle oder viele einzelne. Ich trenne sie nach Menschen und prüfe sie.", "Drop the PDF from the payroll office here, one for all or many single ones. I split it by person and check it.")}</p>
      {#if before.value}<p class="says"><a class="lk" href="/payroll/{before.value.month.slice(0, 7)}">{t(`Für ${monthName(before.value.month)} wartet noch etwas auf dich`, `Something for ${monthName(before.value.month)} is waiting for you`)}</a></p>{/if}
    </div>
    <div class="acts">{@render choose(!!sent, t("PDF auswählen", "Choose the PDF"))}{#if sent && to}<button class="b l" onclick={() => (asks = { ask: t(`die Abrechnungen für ${m} sind noch nicht bei uns. Können Sie sie bitte schicken, sobald sie fertig sind?`, `the payslips for ${m} have not reached us yet. Could you please send them as soon as they are ready?`) })}>{t("Nachfragen", "Ask them")}</button>{/if}</div>
    {#if doing.fault}<div class="full">{@render trouble()}</div>{/if}
  </section>
{:else}
  <section class="card" class:need={open.length} class:zoned={over}>
    <h2 class="ct"><Icon name="files" />{t("Abrechnungen", "Payslips")}<span class="end">{@render choose(false, doing.now ? t("Ich lese …", "Reading …") : t("Noch eine ablegen", "Add another"))}</span></h2>
    <p class="big">
      {#if !open.length}{slips.length === 1 ? t(`${slips[0]!.name} hat die Abrechnung.`, `${slips[0]!.name} has the payslip.`) : t("Alle haben ihre Abrechnung.", "Everyone has their payslip.")}
      {:else if !odd.length}{slips.length === 1 ? t("Die Abrechnung passt.", "The payslip fits.") : t(`Alle ${slips.length} passen.`, `All ${slips.length} fit.`)}
      {:else}{t(`${fits} von ${slips.length} passen.`, `${fits} of ${slips.length} fit.`)}{/if}
    </p>
    <p class="says">
      {#if open.length}{t("Name, Gehalt und Einmalzahlungen habe ich mit dem verglichen, was hier steht. Drück auf ein Blatt, um es zu lesen.", "I compared names, pay and one-offs with what is kept here. Press a sheet to read it.")}
      {:else}{t(`Ausgeteilt ${day(given.map((s) => s.given!).sort().at(-1)!)}. Jeder sieht nur die eigene, in der eigenen Akte.`, `Handed out ${day(given.map((s) => s.given!).sort().at(-1)!)}. Everyone sees only their own, in their own file.`)}{/if}
    </p>
    {#if doing.fault}<div class="gap">{@render trouble()}</div>{/if}
    <ul class="shelf">
      {#each shown as s, i (s.id)}
        {@const bad = !!s.doubts?.length && !s.given}
        <li style:--i={Math.min(i, 24)}><button class="slip" class:bad class:off={!s.given && !goes(s)} title={s.name} aria-label="{s.name || t('Ohne Namen', 'No name')}: {s.given ? t('ausgeteilt', 'handed out') : bad ? s.doubts!.map((d) => d.words).join(' ') : goes(s) ? t('passt', 'fits') : t('bleibt hier', 'stays here')}" onclick={() => (looks = s.id)}>
          <span class="pap" aria-hidden="true"><i></i><i></i><i></i><i></i>{#if s.given}<span class="st"><Icon name="check" size={11} /></span>{:else if bad}<span class="st">{s.person ? "!" : "?"}</span>{/if}</span>
          <span class="nm">{#if s.name}<Avatar name={s.name} size={22} />{/if}<span class="cut">{s.name ? first(s.name) : t("Wer?", "Who?")}</span></span>
        </button></li>
      {/each}
    </ul>
    {#if shown.length < slips.length}<button class="lk" onclick={() => (wide = true)}>{t(`Alle ${slips.length} zeigen`, `Show all ${slips.length}`)}</button>{/if}

    {#if odd.length || all.lack.length}
      <ul class="odds">
        {#each odd as s (s.id)}
          <li>{#if s.name}<Avatar name={s.name} size={36} />{:else}<span class="q" aria-hidden="true">?</span>{/if}
            <div><b>{s.name || t("Eine Seite ohne sicheren Namen", "A page without a sure name")}</b><span class="says">{#each s.doubts ?? [] as d (d.words)}{d.words}{" "}{/each}{s.asked ? t(`Gefragt ${day(s.asked)}.`, `Asked ${day(s.asked)}.`) : ""}</span></div>
            <div class="acts">{#if s.ask && !s.asked}<button class="b l" onclick={() => (asks = { person: s.person, ask: s.ask! })}>{t("Nachfragen", "Ask them")}</button>{/if}<button class="b l" onclick={() => (looks = s.id)}>{s.person ? t("Ansehen", "Have a look") : t("Zuordnen", "Assign")}</button></div></li>
        {/each}
        {#each all.lack as l (l.person)}
          <li><Avatar name={l.name} size={36} /><div><b>{l.name}</b><span class="says">{l.asked ? t(`Es ist noch keine da. Gefragt ${day(l.asked)}.`, `There is none yet. Asked ${day(l.asked)}.`) : t("Es ist keine Abrechnung dabei.", "There is no payslip.")}</span></div>
            {#if !l.asked}<div class="acts"><button class="b l" onclick={() => (asks = { person: l.person, ask: l.ask })}>{t("Nachfragen", "Ask them")}</button></div>{/if}</li>
        {/each}
      </ul>
    {/if}

    {#if handing.fault}<div class="gap"><Fault fault={handing.fault} small /></div>{/if}
    {#if open.length}
      <div class="acts give">
        <button class="b p l" disabled={handing.now || !going.length} onclick={hand}>{going.length === 1 ? t(`Die von ${first(going[0]!.name!)} austeilen`, `Hand out ${first(going[0]!.name!)}'s`) : going.length === slips.length ? t(`Alle ${going.length} austeilen`, `Hand out all ${going.length}`) : t(`${going.length} austeilen`, `Hand out ${going.length}`)}</button>
        <p class="says small">{open.length === going.length ? t("Jeder bekommt nur die eigene, in die eigene Akte.", "Everyone gets only their own, into their own file.") : open.length - going.length === 1 ? t("Eine bleibt hier, bis sie geklärt ist.", "One stays here until it is cleared up.") : t(`${open.length - going.length} bleiben hier, bis sie geklärt sind.`, `${open.length - going.length} stay here until they are cleared up.`)}</p>
      </div>
    {/if}
    {#if print.length}
      <div class="acts give"><a class="b l" class:p={!open.length} href="/api/payslips/{month}.pdf" target="_blank" rel="noreferrer">{print.length === 1 ? t("Eine drucken", "Print one") : t(`${print.length} drucken`, `Print ${print.length}`)}</a>
        <p class="says small">{print.length === 1 ? t(`${names(print)} hat hier kein Konto und bekommt sie auf Papier.`, `${names(print)} has no account here and gets it on paper.`) : t(`${names(print)} haben hier kein Konto und bekommen sie auf Papier.`, `${names(print)} have no account here and get them on paper.`)}</p></div>
    {/if}
  </section>
{/if}

{#if one}
  {#key one.id + one.person}<SlipSheet slip={one} stays={!goes(one)} onkeep={() => ((turned[one.id] = !turned[one.id]), (looks = undefined))} onask={() => ((asks = { person: one.person, ask: one.ask ?? "" }), (looks = undefined))} onclose={() => (looks = undefined)} ondone={again} />{/key}
{/if}
{#if asks}<AskOffice {month} {to} {...asks} onclose={() => (asks = undefined)} ondone={again} />{/if}

<style>
  .zone {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s4) var(--s5);
    outline: 2px dashed transparent;
    outline-offset: -8px;
    transition: outline-color var(--d1) var(--ease);
  }
  .zone > div:not(.acts) {
    display: grid;
    gap: 4px;
  }
  .zone .says {
    max-width: 68ch;
  }
  .zone.over,
  .zoned {
    outline: 2px dashed var(--ink);
    outline-offset: -8px;
  }
  .full {
    grid-column: 1 / -1;
  }
  .file {
    position: relative;
    cursor: pointer;
  }
  .file.off {
    opacity: 0.55;
  }
  .file:focus-within {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .pw {
    display: grid;
    gap: 8px;
  }
  .pw .in {
    flex: 0 1 16.25rem;
  }
  .ct .file {
    height: var(--h-m);
    padding: 0 14px;
    font-size: var(--t-sm);
  }
  .big {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.15;
    text-wrap: balance;
  }
  .big + .says {
    max-width: 68ch;
    margin-top: 6px;
  }
  .gap {
    margin-top: var(--s4);
  }
  .shelf {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.25rem, 1fr));
    gap: 6px;
    margin: var(--s5) -8px var(--s4);
  }
  .shelf li {
    animation: popin 0.4s var(--ease) both;
    animation-delay: calc(var(--i) * 24ms);
  }
  .slip {
    display: grid;
    justify-items: center;
    gap: 10px;
    width: 100%;
    padding: 12px 4px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    transition: background var(--d1) var(--ease);
  }
  .slip:hover {
    background: var(--tint-ink);
  }
  .slip:hover .pap {
    translate: 0 -3px;
  }
  .pap {
    position: relative;
    display: grid;
    align-content: start;
    gap: 5px;
    width: 3.25rem;
    height: 70px;
    padding: 11px 9px;
    border-radius: 6px;
    background: light-dark(#fff, color-mix(in oklch, var(--ink) 12%, var(--surface)));
    box-shadow:
      0 0 0 1px color-mix(in oklch, var(--ink) 10%, transparent),
      0 6px 16px -8px color-mix(in oklch, #000 40%, transparent);
    transition: translate var(--d2) var(--ease);
  }
  .pap i {
    height: 3px;
    border-radius: 2px;
    background: color-mix(in oklch, var(--ink) 18%, transparent);
  }
  .pap i:nth-child(1) {
    width: 55%;
  }
  .pap i:nth-child(3) {
    width: 80%;
  }
  .pap i:nth-child(4) {
    height: 5px;
    margin-top: 14px;
    background: var(--light);
  }
  .bad .pap {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .off .pap {
    opacity: 0.55;
  }
  .off.bad .pap {
    opacity: 1;
  }
  .off .pap i:nth-child(4) {
    background: color-mix(in oklch, var(--ink) 18%, transparent);
  }
  .st {
    position: absolute;
    top: -7px;
    right: -7px;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: 0.75rem;
    font-weight: 700;
    line-height: 1;
  }
  .slip:not(.bad) .st {
    background: var(--ok);
  }
  .nm {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    max-width: 100%;
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .odds {
    display: grid;
    margin-bottom: var(--s4);
    border-top: 1px solid var(--field);
  }
  .odds li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    padding: 14px 0;
    border-bottom: 1px solid var(--field);
  }
  .odds li > div:nth-child(2) {
    display: grid;
    flex: 1 1 12.5rem;
    min-width: 0;
  }
  .q {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--field);
    font-weight: 600;
  }
  .give {
    gap: 10px 18px;
  }
  .give + .give {
    margin-top: 12px;
  }
  .give p {
    flex: 1 1 13.75rem;
  }
  @media (max-width: 45em) {
    .zone {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .zone .acts {
      grid-column: 1 / -1;
    }
    .shelf {
      grid-template-columns: repeat(auto-fill, minmax(4.625rem, 1fr));
    }
    .odds .acts {
      padding-left: 50px;
    }
  }
</style>
