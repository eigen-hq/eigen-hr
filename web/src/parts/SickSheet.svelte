<script lang="ts">
  // "I am ill" in one press, and the same for a sick child. Nobody asks what
  // someone has.
  import { data, Doing, first as firstName, lastAct, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type SickState } from "../api.ts";
  import { add, iso, longDay } from "../words.ts";
  import AccidentSheet from "./accident/AccidentSheet.svelte";
  import LinkSheet from "./accident/LinkSheet.svelte";
  let { person, name = "", child = false, accident, hr = false, open, onclose, ondone }: { person?: string; name?: string; /** Their child is, not they. */ child?: boolean; /** It comes from this accident. */ accident?: string; /** Looks after people. */ hr?: boolean; /** A sickness without an end: ask only for that. */ open?: SickState; onclose: () => void; ondone?: () => void } = $props();
  const today = iso(new Date());
  let since = $state(today), until = $state(""), note = $state(""), half = $state(false), same = $state("");
  // svelte-ignore state_referenced_locally
  let kid = $state(child);
  const year = data(async () => (kid ? (await api.getFamily({ person })).sick : undefined), ["absences"]);
  const doing = new Doing();
  // What was in the way of these days says nothing about other ones.
  $effect(() => {
    if ([kid, since, until, half].length) doing.fault = undefined;
  });
  /** They are off anyway: nothing to enter, only to close. */
  const free = $derived(kid && doing.fault?.code === "free-anyway");
  const home = () =>
    doing.do(async () => {
      const a = await api.sickChild({ person, first: since, last: until || since });
      const pay = a.paidTo && a.paidTo < a.last! ? t(` Bis zum ${longDay(a.paidTo)} läuft das Gehalt weiter, danach zahlt die Krankenkasse.`, ` Pay goes on until ${longDay(a.paidTo)}, then the health insurer pays.`) : "";
      tell((person ? t("Eingetragen.", "Entered.") : t("Gute Besserung an dein Kind. Hier ist alles geregelt.", "Get well soon to your child. Everything is settled here.")) + (a.says ? ` ${a.says}` : "") + pay, { undo: true });
      ondone?.();
      onclose();
    }, true);
  let act: number | undefined;
  const save = (clear = false) =>
    doing.do(async () => {
      const a = await api.saySick({ person, first: since, last: until || undefined, half: half && since === today, doctorTo: note || undefined, accident, sameAs: same || undefined, clear: clear || undefined });
      act = lastAct();
      told = a?.told ?? "";
      ondone?.();
      if (a?.shifts?.length && !a.accident) return (ends = a), (until = ""), undefined;
      if (a) said();
      if (a?.accident) link = a.accident;
      else onclose();
    }, true);
  /** Who is ill wants to know one thing: does my boss know. */
  let told = $state("");
  const well = $derived(t("Gute Besserung.", "Get well soon.") + (told ? ` ${told}` : ""));
  const said = () => tell(person ? t("Eingetragen.", "Entered.") : well, { act });
  // Nobody knows until when, and there are shifts to come: that one question more.
  // svelte-ignore state_referenced_locally
  let ends = $state.raw<SickState | undefined>(open);
  const later = () => {
    if (!open) said();
    onclose();
  };
  const end = () =>
    doing.do(async () => {
      if (await api.saySick({ person, first: ends!.first, last: until })) tell(person ? t("Eingetragen. Die Schichten bis dahin sind frei.", "Entered. The shifts until then are open.") : t("Danke. Deine Schichten bis dahin sind frei, jemand kann einspringen.", "Thank you. Your shifts until then are open, somebody can step in."), { undo: true });
      ondone?.();
      onclose();
    }, true);
  /** Their earlier times ill, for "the same as then": the six weeks of pay count on. */
  const before = data(async () => (kid || (person && !hr) ? [] : (await api.getPerson({ person: person ?? "me" })).absences.filter((a) => a.kind === "sick" && a.state === "yes" && a.last && a.last >= add(today, -365))), ["absences"]);
  const earlier = $derived((before.value ?? []).filter((a) => a.last! < since));
  let link = $state.raw<{ id: string; asks: string }>(), hurt = $state(false);
</script>

{#if link}<LinkSheet {...link} {onclose} {ondone} />
{:else if ends}
<Sheet title={person ? t(`Bis wann ist ${firstName(name)} krank?`, `Until when is ${firstName(name)} ill?`) : t("Bis wann, ungefähr?", "Until when, roughly?")} onclose={later}>
  <div class="stack">
    <p class="says">{open ? "" : person ? t("Eingetragen. ", "Entered. ") : well + " "}{ends.says?.at(-1)}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    <div class="seg" role="radiogroup" aria-label={t("Bis wann?", "Until when?")}>
      {#each [[add(today, 1), t("Bis morgen", "Until tomorrow")], [add(today, 3), t("Drei Tage", "Three days")], [add(today, 7), t("Eine Woche", "A week")]] as [d, w] (w)}<button type="button" role="radio" aria-checked={until === d} onclick={() => (until = d!)}>{w}</button>{/each}
    </div>
    <label class="field"><span>{t("Letzter kranker Tag", "Last day ill")}</span><input type="date" bind:value={until} min={today} /></label>
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !until} onclick={end}>{t("Eintragen", "Enter it")}</button>
    <button class="b q l" onclick={later}>{t("Weiß ich noch nicht", "I do not know yet")}</button>
  {/snippet}
</Sheet>
{:else if hurt}<AccidentSheet {person} {name} {onclose} {ondone} />
{:else}
<Sheet title={kid ? (person ? t(`Das Kind von ${firstName(name)} ist krank`, `${firstName(name)}'s child is sick`) : t("Dein Kind ist krank", "Your child is sick")) : person ? t(`${firstName(name)} ist krank`, `${firstName(name)} is ill`) : t("Du bist krank", "You are ill")} {onclose}>
  <div class="stack">
    {#if !person || child}
      <div class="seg who" role="radiogroup" aria-label={t("Wer ist krank?", "Who is ill?")}>
        <button type="button" role="radio" aria-checked={!kid} onclick={() => (kid = false)}>{person ? firstName(name) : t("Ich", "I am")}</button>
        <button type="button" role="radio" aria-checked={kid} onclick={() => ((kid = true), (since = today), (until = ""), year.again())}>{person ? t("Das Kind", "The child") : t("Mein Kind", "My child")}</button>
      </div>
    {/if}
    {#if kid}
      <p class="says">{person ? t("Niemand muss zustimmen, das Kind braucht jemanden. Die anderen sehen nur, dass jemand nicht da ist.", "Nobody has to agree, the child needs someone. The others only see that someone is away.") : t("Bleib bei deinem Kind. Zustimmen muss niemand, und die anderen erfahren nur, dass du nicht da bist.", "Stay with your child. Nobody has to agree, and the others only hear that you are away.")}</p>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      <div class="seg" role="radiogroup" aria-label={t("Wie lange?", "How long?")}>
        {#each [["", t("Nur heute", "Only today")], [add(today, 1), t("Bis morgen", "Until tomorrow")], [add(today, 2), t("Drei Tage", "Three days")]] as [d, w] (w)}<button type="button" role="radio" aria-checked={since === today && until === d} onclick={() => ((since = today), (until = d!))}>{w}</button>{/each}
      </div>
      <details>
        <summary>{t("Andere Tage", "Other days")}</summary>
        <div class="pair">
          <label class="field"><span>{t("Vom", "From")}</span><input type="date" bind:value={since} /></label>
          <label class="field"><span>{t("bis", "to")}</span><input type="date" bind:value={until} min={since} /></label>
        </div>
      </details>
      {#if year.value}
        <p class="says small">{year.value.says}</p>
      {/if}
    {:else}
    <p class="says">{person ? t("Was jemand hat, trägst du nirgends ein, und niemand sonst sieht den Grund.", "What someone has is entered nowhere, and nobody else sees the reason.") : t("Leg dich hin. Wer dich vertritt, erfährt nur, dass du nicht da bist. Was du hast, will hier niemand wissen.", "Lie down. Whoever covers for you only hears that you are away. Nobody here wants to know what you have.")}</p>
    {#if doing.fault}
      <Fault fault={doing.fault} small />
      {#if doing.fault.code === "worked"}<button type="button" class="b own" disabled={doing.now} onclick={() => save(true)}>{t("Stunden herausnehmen und krank eintragen", "Take the hours out and enter sick")}</button>{/if}
    {/if}
    <div class="seg" role="radiogroup" aria-label={t("Seit wann", "Since when")}>
      <button type="button" role="radio" aria-checked={since === today && !half} onclick={() => ((since = today), (half = false))}>{t("Seit heute", "Since today")}</button>
      <button type="button" role="radio" aria-checked={since === today && half} onclick={() => ((since = today), (half = true))}>{t("Heute früher weg", "Leaving early today")}</button>
      <button type="button" role="radio" aria-checked={since === add(today, -1)} onclick={() => ((since = add(today, -1)), (half = false))}>{t("Seit gestern", "Since yesterday")}</button>
    </div>
    <details>
      <summary>{t("Ich weiß schon mehr", "I know more already")}</summary>
      <div class="pair">
        <label class="field"><span>{t("Seit", "Since")}</span><input type="date" bind:value={since} max={today} /></label>
        <label class="field"><span>{t("Voraussichtlich bis", "Probably until")}</span><input type="date" bind:value={until} min={since} /></label>
        <label class="field"><span>{t("Krankgeschrieben bis", "Signed off until")}</span><input type="date" bind:value={note} min={since} /></label>
      </div>
      {#if earlier.length}
        <label class="field same"><span>{t("Dieselbe Krankheit wie früher?", "The same illness as before?")}</span>
          <select bind:value={same}>
            <option value="">{t("Nein, oder weiß ich nicht", "No, or I do not know")}</option>
            {#each earlier as a (a.id)}<option value={a.first}>{t(`Ja, wie vom ${longDay(a.first)} bis ${longDay(a.last!)}`, `Yes, as from ${longDay(a.first)} to ${longDay(a.last!)}`)}</option>{/each}
          </select>
          <small>{t("Welche es ist, bleibt bei dir. Ist es dieselbe, zählen die Tage von damals zu den sechs Wochen, in denen die Firma weiterzahlt.", "Which one it is stays with you. If it is the same, the days back then count towards the six weeks the company goes on paying.")}</small>
        </label>
      {/if}
    </details>
    {#if !accident}<button type="button" class="b q own" onclick={() => (hurt = true)}>{t("War es ein Unfall bei der Arbeit?", "Was it an accident at work?")}</button>{/if}
    {/if}
  </div>
  {#snippet foot()}
    {#if free}<button class="b p l" onclick={onclose}>{t("Alles klar", "All right")}</button>
    {:else}<button class="b p l" disabled={doing.now} onclick={() => void (kid ? home() : save())}>{kid && !person ? t("Ich bleibe zu Hause", "I stay at home") : person ? t("Eintragen", "Enter it") : t("Krank melden", "Say I am ill")}</button>
    <button class="b q l" onclick={onclose}>{t("Doch nicht", "Not after all")}</button>{/if}
  {/snippet}
</Sheet>
{/if}

<style>
  .pair {
    margin-top: 12px;
  }
  .own {
    justify-self: start;
  }
  .q.own {
    margin-left: -4px;
  }
  .same {
    margin-top: 12px;
  }
</style>
