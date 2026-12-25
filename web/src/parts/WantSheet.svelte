<script lang="ts">
  // A paper for a landlord, a bank, a visa: pick what it is for, see the
  // letter as it will be, leave out what is nobody's business, ask for it.
  import { data, Doing, first, go, lang as mine0, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import Letterhead from "./Letterhead.svelte";
  import { looksAfter } from "./hr.ts";
  let { me, person, name, leaves = false, onclose }: { me: Me; person: string; name: string; leaves?: boolean; onclose: () => void } = $props();
  const mine = $derived(person === me.more.id);
  type Use = "home" | "bank" | "visa" | "nursery" | "job" | "other" | "leave" | "reference";
  const uses = $derived<[Use, string][]>([
    ...(leaves ? [["leave", t("Urlaub, zum Abschied", "Leave, for the farewell")] as [Use, string]] : []),
    ["home", t("Wohnung", "Landlord")], ["bank", t("Bank", "Bank")], ["visa", t("Visum", "Visa")], ["nursery", t("Kita", "Nursery")], ["job", t("Nächste Stelle", "Next employer")], ["other", t("Etwas anderes", "Something else")],
    ...(leaves ? [] : [["reference", t("Zwischenzeugnis", "Interim reference")] as [Use, string]]),
  ]);
  // svelte-ignore state_referenced_locally
  let use = $state<Use>(leaves ? "leave" : "home"), lang = $state<string>(mine0), facts = $state.raw<string[]>();
  const look = data(() => api.lookAtConfirmation({ person, for: use, lang, facts }), ["people", "terms", "absences", "settings"]);
  const c = $derived(look.value);
  const turn = (k: string) => (facts = (c?.facts ?? []).filter((f) => (f.key === k ? !f.on : f.on)).map((f) => f.key));
  const hrs = data(looksAfter, ["settings"]);
  const others = $derived((hrs.value ?? []).filter((p) => p.id !== me.more.id));
  /** Whoever looks after people confirms it here and now, only their own someone else does. */
  const direct = $derived(!!me.more.hr && (!mine || !others.length) && use !== "reference");
  const who = $derived(others.length === 1 ? first(others[0]!.name) : t("das Personal", "HR"));
  const doing = new Doing();
  const ask = () =>
    doing.do(async () => {
      const x = await api.askForConfirmation({ person, for: use, lang, facts });
      if (direct) {
        const p = await api.handOutConfirmation({ id: x.id! });
        tell(mine ? t("Fertig.", "Done.") : t(`Bestätigt. ${first(name)} hat sie jetzt in der Akte.`, `Confirmed. ${first(name)} has it in the file now.`));
        onclose();
        return go("/papers/" + p.id);
      }
      tell(t(`Gefragt. Sobald ${who} Ja sagt, liegt sie in deiner Akte.`, `Asked. As soon as ${who} says yes it is in your file.`), { undo: true });
      onclose();
    }, true);
</script>

<Sheet wide title={mine ? t("Wofür brauchst du eine Bescheinigung?", "What do you need a confirmation for?") : t(`Eine Bescheinigung für ${first(name)}`, `A confirmation for ${first(name)}`)} {onclose}>
  <div class="stack">
    <div class="chips" role="radiogroup" aria-label={t("Wofür?", "What for?")}>{#each uses as [k, w] (k)}<button class="chip" role="radio" aria-checked={use === k} onclick={() => ((use = k), (facts = undefined))}>{w}</button>{/each}</div>
    {#if look.fault}<Fault fault={look.fault} small />
    {:else if use === "reference"}
      <p class="says">{t("Ein Zwischenzeugnis beschreibt deine Arbeit, während du hier bist. Das ist üblich, wenn sich viel ändert, zum Beispiel die Leitung, oder vor einer längeren Pause. Jemand, der deine Arbeit kennt, schreibt es, deshalb dauert es ein paar Tage.", "An interim reference describes your work while you are here. It is common when a lot changes, such as the lead, or before a longer break. Someone who knows your work writes it, so it takes a few days.")}</p>
    {:else}
      {#if c && c.facts.length}
        <div class="field"><span>{t("Das steht darin. Was niemanden angeht, drückst du weg.", "What it says. Press away what is nobody's business.")}</span>
          <div class="chips">{#each c.facts as f (f.key)}<button class="chip f" aria-pressed={f.on} onclick={() => turn(f.key)}>{f.label}</button>{/each}</div></div>
      {/if}
      <article class="pap" aria-busy={!c}>
        {#if c}<Letterhead /><h2>{c.title}</h2><Prose text={c.words} />{:else}<div class="wait"></div>{/if}
      </article>
      {#each c?.hints ?? [] as x (x)}<p class="says small">{x}</p>{/each}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !!look.fault || !c} onclick={ask}>{direct ? t("Bestätigen und aushändigen", "Confirm and hand out") : mine ? t(`${others.length === 1 ? who : "Personal"} darum bitten`, `Ask ${who} for it`) : t("Anfragen", "Ask for it")}</button>
    {#if use !== "reference"}<div class="seg end" role="radiogroup" aria-label={t("Sprache der Bescheinigung", "Language of the confirmation")}>{#each [["de", "Deutsch"], ["en", "English"]] as [k, w] (k)}<button role="radio" aria-checked={lang === k} onclick={() => (lang = k!)}>{w}</button>{/each}</div>{/if}
  {/snippet}
</Sheet>

<style>
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip[aria-checked="true"],
  .chip[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .f[aria-pressed="false"] {
    color: var(--t2);
    text-decoration: line-through;
  }
  .pap {
    min-height: 240px;
    padding: clamp(20px, 6cqi, 44px);
    border-radius: var(--r-md);
    background: light-dark(#fff, color-mix(in oklch, var(--ink) 7%, var(--surface)));
    box-shadow:
      0 0 0 1px color-mix(in oklch, var(--ink) 8%, transparent),
      0 14px 32px -20px color-mix(in oklch, #000 50%, transparent);
  }
  .pap .wait {
    height: 200px;
  }
  h2 {
    margin-bottom: 0.9em;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .end {
    margin-left: auto;
  }
</style>
