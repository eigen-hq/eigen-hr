<script lang="ts">
  // Someone's details, or what only the payroll needs. What starts on a day to
  // come, a move or another lead, gets that day and waits for it.
  import { Doing, first, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type File, type Mate } from "../api.ts";
  import { add, iso, regions } from "../words.ts";
  let { file, hr, mine, pay, people, onclose, ondone }: { file: File; hr: boolean; mine: boolean; pay: boolean; people: Mate[]; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const p = file.person, pf = file.payFacts;
  const was = { name: p.name, ownMail: p.ownMail ?? "", phone: p.phone ?? "", born: p.born ?? "", street: p.street ?? "", town: p.town ?? "", title: p.title, team: p.team, lead: p.lead, region: (p.region ?? "") as string, start: p.start ?? "", number: p.number ?? "", iban: pf?.iban ?? "", taxId: pf?.taxId ?? "", socialNo: pf?.socialNo ?? "", insurer: pf?.insurer ?? "", privateInsured: pf?.privateInsured ?? false };
  const f = $state({ ...was, from: "" });
  // svelte-ignore state_referenced_locally
  const said = new Said(f, reads(pay ? "facts" : "details", p.id), { fresh: false });
  /** Whom this person leads, and who is to lead them all instead. */
  const led = $derived(people.filter((x) => x.lead === p.id && x.id !== p.id && x.stage !== "left"));
  let teamTo = $state("");
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      // Only what changed goes along, so nobody overwrites what someone else changed meanwhile.
      const change: Record<string, unknown> = Object.fromEntries(Object.entries(f).filter(([k, x]) => k !== "from" && x !== was[k as keyof typeof was]));
      if (teamTo) change.teamTo = teamTo;
      if (Object.keys(change).length) {
        const { says } = await api.changePerson({ id: p.id, ...change, from: f.from || undefined });
        tell(says || t("Steht in der Akte.", "It is in the file."), { undo: true });
        ondone();
      }
      onclose();
    }, true);
</script>

<Sheet title={pay ? (mine ? t("Damit dein Gehalt pünktlich kommt", "So your pay comes on time") : t("Für den Lohn", "For the payroll")) : t("Angaben ändern", "Change details")} {onclose}>
  <form class="stack" id="edit" novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
    <Say {said} label={mine ? t("Was hat sich bei dir geändert?", "What has changed for you?") : t(`Was hat sich bei ${first(p.name)} geändert?`, `What has changed for ${first(p.name)}?`)} hint={pay ? t("Ab Januar bei der Techniker", "With the Techniker from January") : t("Ab 1. März Gartenstraße 5, 10115 Berlin", "From 1 March Gartenstraße 5, 10115 Berlin")} />
    {#if pay}
      <p class="says">{t("Das sieht nur, wer sich um das Personal kümmert, und die Lohnabrechnung.", "Only who looks after people sees this, and the payroll.")}</p>
      <label class="field"><span>{t("IBAN", "IBAN")}</span><input bind:value={f.iban} autocomplete="off" spellcheck="false" /></label>
      <label class="field"><span>{t("Steuer-Identifikationsnummer, elf Ziffern, steht auf jedem Steuerbescheid", "Tax identification number, eleven digits, on every tax assessment")}</span><input bind:value={f.taxId} inputmode="numeric" autocomplete="off" /></label>
      <label class="field"><span>{t("Sozialversicherungsnummer, steht auf dem Ausweis der Rentenversicherung", "Social security number, on the pension insurance card")}</span><input bind:value={f.socialNo} autocomplete="off" spellcheck="false" /></label>
      <label class="field"><span>{t("Krankenkasse", "Health insurance")}</span><input bind:value={f.insurer} /></label>
      <label class="field"><span>{t("Ab wann? Leer heißt ab sofort", "From when? Empty means at once")}</span><input type="date" bind:value={f.from} min={add(iso(new Date()), 1)} /></label>
      <label class="check"><input type="checkbox" bind:checked={f.privateInsured} /><span>{t("Privat versichert", "Privately insured")}</span></label>
    {:else}
      <div class="pair">
        <label class="field"><span>{t("Ab wann? Leer heißt ab sofort", "From when? Empty means at once")}</span><input type="date" bind:value={f.from} min={add(iso(new Date()), 1)} /></label>
        <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={f.phone} /></label>
        <label class="field"><span>{t("Straße und Hausnummer", "Street and number")}</span><input bind:value={f.street} /></label>
        <label class="field"><span>{t("Postleitzahl und Ort", "Postcode and town")}</span><input bind:value={f.town} /></label>
        <label class="field"><span>{t("Private Mailadresse", "Private mail address")}</span><input type="email" bind:value={f.ownMail} /></label>
        <label class="field"><span>{t("Geboren am", "Born on")}</span><input type="date" bind:value={f.born} /></label>
      </div>
      {#if hr}<label class="field"><span>{t("Name", "Name")}</span><input bind:value={f.name} required /></label>{/if}
      {#if hr}
        <div class="pair">
          <label class="field"><span>{t("Aufgabe", "Job title")}</span><input bind:value={f.title} /></label>
          <label class="field"><span>{t("Team", "Team")}</span><input bind:value={f.team} list="teams2" /></label>
          <label class="field"><span>{t("Leitung", "Lead")}</span><select bind:value={f.lead}><option value="">{t("Niemand", "Nobody")}</option>{#each people.filter((x) => x.id !== p.id && x.stage === "here") as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select></label>
          <label class="field"><span>{t("Arbeitet in", "Works in")}</span><select bind:value={f.region}><option value="">{t("wie die Firma", "as the company")}</option>{#each regions as [k, n] (k)}<option value={k}>{n}</option>{/each}</select></label>
          <label class="field"><span>{t("Erster Tag", "First day")}</span><input type="date" bind:value={f.start} /></label>
          <label class="field"><span>{t("Personalnummer", "Staff number")}</span><input bind:value={f.number} /></label>
        </div>
        {#if led.length && !p.end}<label class="field"><span>{led.length === 1 ? t(`Wer leitet ${led[0]!.name}?`, `Who leads ${led[0]!.name}?`) : t(`Wer leitet die ${led.length} aus dem Team?`, `Who leads the ${led.length} of the team?`)}</span><select bind:value={teamTo}><option value="">{p.name}</option>{#each people.filter((x) => x.id !== p.id && x.stage === "here") as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select></label>{/if}
        <datalist id="teams2">{#each [...new Set(people.map((x) => x.team).filter(Boolean))] as x (x)}<option value={x}></option>{/each}</datalist>
      {/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="edit" disabled={doing.now}>{t("Neue Angaben eintragen", "Enter the new details")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>
