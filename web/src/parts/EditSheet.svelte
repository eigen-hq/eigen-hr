<script lang="ts">
  // Someone's details, or what only the payroll needs. What starts on a day to
  // come, a move or another lead, gets that day and waits for it.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type File, type Mate } from "../api.ts";
  import { add, iso, regions } from "../words.ts";
  let { file, hr, mine, pay, people, onclose, ondone }: { file: File; hr: boolean; mine: boolean; pay: boolean; people: Mate[]; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const p = file.person, f = file.payFacts;
  let v = $state({ name: p.name, ownMail: p.ownMail ?? "", phone: p.phone ?? "", born: p.born ?? "", street: p.street ?? "", town: p.town ?? "", title: p.title, team: p.team, lead: p.lead, region: (p.region ?? "") as string, start: p.start ?? "", number: p.number ?? "" });
  let w = $state({ iban: f?.iban ?? "", taxId: f?.taxId ?? "", socialNo: f?.socialNo ?? "", insurer: f?.insurer ?? "", privateInsured: f?.privateInsured ?? false });
  /** Whom this person leads, and who is to lead them all instead. */
  const led = $derived(people.filter((x) => x.lead === p.id && x.id !== p.id && x.stage !== "left"));
  let teamTo = $state(""), from = $state("");
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const was: Record<string, unknown> = pay ? { iban: f?.iban ?? "", taxId: f?.taxId ?? "", socialNo: f?.socialNo ?? "", insurer: f?.insurer ?? "", privateInsured: f?.privateInsured ?? false } : { name: p.name, ownMail: p.ownMail ?? "", phone: p.phone ?? "", born: p.born ?? "", street: p.street ?? "", town: p.town ?? "", title: p.title, team: p.team, lead: p.lead, region: p.region ?? "", start: p.start ?? "", number: p.number ?? "" };
      const now: Record<string, unknown> = pay ? w : v;
      // Only what changed goes along, so nobody overwrites what someone else changed meanwhile.
      const change = Object.fromEntries(Object.entries(now).filter(([k, x]) => x !== was[k]));
      if (teamTo) change.teamTo = teamTo;
      if (Object.keys(change).length) {
        const { says } = await api.changePerson({ id: p.id, ...change, from: from || undefined });
        tell(says || t("Steht in der Akte.", "It is in the file."), { undo: true });
        ondone();
      }
      onclose();
    }, true);
</script>

<Sheet title={pay ? (mine ? t("Damit dein Gehalt pünktlich kommt", "So your pay comes on time") : t("Für den Lohn", "For the payroll")) : t("Angaben ändern", "Change details")} {onclose}>
  <form class="stack" id="edit" onsubmit={(e) => (e.preventDefault(), save())}>
    {#if pay}
      <p class="says">{t("Das sieht nur, wer sich um das Personal kümmert, und die Lohnabrechnung.", "Only who looks after people sees this, and the payroll.")}</p>
      <label class="field"><span>{t("IBAN", "IBAN")}</span><input bind:value={w.iban} autocomplete="off" spellcheck="false" data-first /></label>
      <label class="field"><span>{t("Steuer-Identifikationsnummer, elf Ziffern, steht auf jedem Steuerbescheid", "Tax identification number, eleven digits, on every tax assessment")}</span><input bind:value={w.taxId} inputmode="numeric" autocomplete="off" /></label>
      <label class="field"><span>{t("Sozialversicherungsnummer, steht auf dem Ausweis der Rentenversicherung", "Social security number, on the pension insurance card")}</span><input bind:value={w.socialNo} autocomplete="off" spellcheck="false" /></label>
      <label class="field"><span>{t("Krankenkasse", "Health insurance")}</span><input bind:value={w.insurer} /></label>
      <label class="check"><input type="checkbox" bind:checked={w.privateInsured} /><span>{t("Privat versichert", "Privately insured")}</span></label>
    {:else}
      {#if hr}<label class="field"><span>{t("Name", "Name")}</span><input bind:value={v.name} required /></label>{/if}
      {#if hr}
        <div class="pair">
          <label class="field"><span>{t("Aufgabe", "Job title")}</span><input bind:value={v.title} /></label>
          <label class="field"><span>{t("Team", "Team")}</span><input bind:value={v.team} list="teams2" /></label>
          <label class="field"><span>{t("Leitung", "Lead")}</span><select bind:value={v.lead}><option value="">{t("Niemand", "Nobody")}</option>{#each people.filter((x) => x.id !== p.id && x.stage === "here") as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select></label>
          <label class="field"><span>{t("Arbeitet in", "Works in")}</span><select bind:value={v.region}><option value="">{t("wie die Firma", "as the company")}</option>{#each regions as [k, n] (k)}<option value={k}>{n}</option>{/each}</select></label>
          <label class="field"><span>{t("Erster Tag", "First day")}</span><input type="date" bind:value={v.start} /></label>
          <label class="field"><span>{t("Personalnummer", "Staff number")}</span><input bind:value={v.number} /></label>
        </div>
        {#if led.length && !p.end}<label class="field"><span>{led.length === 1 ? t(`Wer leitet ${led[0]!.name}?`, `Who leads ${led[0]!.name}?`) : t(`Wer leitet die ${led.length} aus dem Team?`, `Who leads the ${led.length} of the team?`)}</span><select bind:value={teamTo}><option value="">{p.name}</option>{#each people.filter((x) => x.id !== p.id && x.stage === "here") as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select></label>{/if}
        <datalist id="teams2">{#each [...new Set(people.map((x) => x.team).filter(Boolean))] as x (x)}<option value={x}></option>{/each}</datalist>
      {/if}
      <div class="pair">
        <label class="field"><span>{t("Private Mailadresse", "Private mail address")}</span><input type="email" bind:value={v.ownMail} /></label>
        <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={v.phone} /></label>
        <label class="field"><span>{t("Straße und Hausnummer", "Street and number")}</span><input bind:value={v.street} /></label>
        <label class="field"><span>{t("Postleitzahl und Ort", "Postcode and town")}</span><input bind:value={v.town} /></label>
        <label class="field"><span>{t("Geboren am", "Born on")}</span><input type="date" bind:value={v.born} /></label>
      </div>
    {/if}
    <label class="field"><span>{pay ? t("Neue Krankenkasse erst ab", "New health insurance only from") : t("Gilt erst ab, etwa bei einem Umzug", "Holds only from, such as for a move")}</span><input type="date" bind:value={from} min={add(iso(new Date()), 1)} /></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="edit" disabled={doing.now}>{t("Speichern", "Save")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>
