<script lang="ts">
  // "I am ill" in one press, and the same for a sick child. Nobody asks what
  // someone has.
  import { data, Doing, first as firstName, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { add, days, iso, longDay } from "../words.ts";
  import AccidentSheet from "./accident/AccidentSheet.svelte";
  import LinkSheet from "./accident/LinkSheet.svelte";
  let { person, name = "", child = false, accident, onclose, ondone }: { person?: string; name?: string; /** Their child is, not they. */ child?: boolean; /** It comes from this accident. */ accident?: string; onclose: () => void; ondone?: () => void } = $props();
  const today = iso(new Date());
  let since = $state(today), until = $state(""), note = $state(""), half = $state(false);
  // svelte-ignore state_referenced_locally
  let kid = $state(child);
  const year = data(async () => (kid ? (await api.getFamily({ person })).sick : undefined), ["absences"]);
  const doing = new Doing();
  const home = () =>
    doing.do(async () => {
      const a = await api.sickChild({ person, first: since, last: until || since });
      const pay = a.paidTo && a.paidTo < a.last! ? t(` Bis zum ${longDay(a.paidTo)} läuft das Gehalt weiter, danach zahlt die Krankenkasse.`, ` Pay goes on until ${longDay(a.paidTo)}, then the health insurer pays.`) : "";
      tell((person ? t("Eingetragen.", "Entered.") : t("Gute Besserung an dein Kind. Hier ist alles geregelt.", "Get well soon to your child. Everything is settled here.")) + pay, { undo: true });
      ondone?.();
      onclose();
    }, true);
  const save = () =>
    doing.do(async () => {
      const a = await api.saySick({ person, first: since, last: until || undefined, half: half && since === today, doctorTo: note || undefined, accident });
      if (a) tell(person ? t("Eingetragen.", "Entered.") : t("Gute Besserung. Ich habe Bescheid gesagt.", "Get well soon. I have told them."), { undo: true });
      ondone?.();
      if (a?.accident) link = a.accident;
      else onclose();
    }, true);
  let link = $state.raw<{ id: string; asks: string }>(), hurt = $state(false);
</script>

{#if link}<LinkSheet {...link} {onclose} {ondone} />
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
        <p class="says small">{year.value.paid ? t(`Das Gehalt läuft jedes Mal bis zu ${days(year.value.paid)} weiter. `, `Pay goes on for up to ${days(year.value.paid)} each time. `) : ""}{t(`Danach zahlt die Krankenkasse, in diesem Jahr bis zu ${days(year.value.one)} je Kind und doppelt so viele, wenn du allein erziehst. Dafür brauchst du vom ersten Tag an eine Bescheinigung der Praxis, oft genügt ein Anruf.`, `Then the health insurer pays, up to ${days(year.value.one)} per child this year and twice as many if you are a single parent. For that you need a note from the practice from the first day on, often a call is enough.`)}{year.value.used ? t(` Bisher waren es ${days(year.value.used)}.`, ` So far it was ${days(year.value.used)}.`) : ""}</p>
      {/if}
    {:else}
    <p class="says">{person ? t("Was jemand hat, trägst du nirgends ein, und niemand sonst sieht den Grund.", "What someone has is entered nowhere, and nobody else sees the reason.") : t("Leg dich hin. Wer dich vertritt, erfährt nur, dass du nicht da bist. Was du hast, will hier niemand wissen.", "Lie down. Whoever covers for you only hears that you are away. Nobody here wants to know what you have.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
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
    </details>
    {#if !accident}<button type="button" class="b q own" onclick={() => (hurt = true)}>{t("War es ein Unfall bei der Arbeit?", "Was it an accident at work?")}</button>{/if}
    {/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now} onclick={() => (kid ? home() : save())}>{kid && !person ? t("Ich bleibe zu Hause", "I stay at home") : person ? t("Eintragen", "Enter it") : t("Krank melden", "Say I am ill")}</button>
    <button class="b q l" onclick={onclose}>{t("Doch nicht", "Not after all")}</button>
  {/snippet}
</Sheet>
{/if}

<style>
  .pair {
    margin-top: 12px;
  }
  .own {
    justify-self: start;
    margin-left: -4px;
  }
</style>
