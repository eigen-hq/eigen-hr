<script lang="ts">
  // A job to fill, as its ad will read.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, money, t, talk, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Job } from "../api.ts";
  import { cents, typed } from "./number.ts";
  let { me, job, onclose, ondone }: { me: Me; job?: Job; onclose: () => void; ondone: (j: Job) => void } = $props();
  // svelte-ignore state_referenced_locally
  let v = $state({ title: job?.title ?? "", words: job?.words ?? "", needs: (job?.needs ?? []).join("\n"), place: job?.place ?? "", hours: job?.hours ?? "", pay: job?.payMore ?? "", street: job?.street ?? "", town: job?.town ?? "", until: job?.until ?? "", start: job?.start ?? "", seats: job?.seats ?? 1, team: job?.team ?? "", lead: job?.lead ?? "" });
  // svelte-ignore state_referenced_locally
  let from = $state(typed(job?.payFrom)), to = $state(typed(job?.payTo)), per = $state(job?.payFrom ? (job.payPer ?? "month") : "month");
  // svelte-ignore state_referenced_locally
  let elsewhere = $state(!!(job?.street || job?.town));
  const rules = data(() => api.getRules({}));
  const home = $derived([rules.value?.settings.street, rules.value?.settings.town].filter(Boolean).join(", "));
  /** What those with the same work earn here: the place to start from. */
  const known = () => ({ title: v.title, team: v.team || undefined, hours: v.hours || undefined });
  let work = $state.raw(known()); // as far as it is typed to the end
  const hint = data(async () => (me.more.hr && work.title.trim() ? api.recommendPay(work) : undefined));
  const offer = $derived(hint.value?.payFrom && (cents(from) !== hint.value.payFrom || cents(to) !== hint.value.payTo) ? hint.value : undefined);
  const take = (o: { payFrom?: number; payTo?: number; payPer?: string }) => ((from = typed(o.payFrom)), (to = typed(o.payTo)), (per = o.payPer ?? "month"));
  const staff = data(() => api.listStaff({}), ["people"]);
  // One sentence is enough: the assistant writes the ad from it, and it waits as a draft to be read.
  // svelte-ignore state_referenced_locally
  const quick = !job && !!me.model;
  let line = $state("");
  const say = () => {
    if (!line.trim()) return;
    onclose();
    void talk.say(t(`Schreib eine Stelle aus: ${line.trim()}`, `Write a job ad: ${line.trim()}`));
  };
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const j = await api.keepJob({ ...v, payFrom: cents(from) ?? 0, payTo: cents(to) ?? 0, payPer: per, until: v.until || undefined, start: v.start || undefined, seats: v.seats || 1, street: elsewhere ? v.street : "", town: elsewhere ? v.town : "", id: job?.id, needs: v.needs.split("\n").map((x) => x.replace(/^[-•]\s*/, "").trim()).filter(Boolean), lead: v.lead || undefined });
      tell(j.says ?? t("Gespeichert.", "Saved."), { undo: true });
      onclose();
      ondone(j);
    }, true);
</script>

<Sheet wide title={job ? t("Stelle ändern", "Change the job") : t("Neue Stelle", "New job")} {onclose}>
  <form class="stack" id="job" onchange={() => (work = known())} onsubmit={(e) => (e.preventDefault(), save())}>
    {#if quick}
      <div class="tosay">
        <label class="field"><span>{t("Wen sucht ihr? Ein Satz reicht, ich schreibe die Anzeige", "Who are you looking for? One sentence is enough, I write the ad")}</span><textarea rows="2" bind:value={line} placeholder={t("Aushilfe am Wochenende für den Verkauf, 10 Stunden, 15 Euro", "Weekend help for the shop, 10 hours, 15 euros")} data-first onkeydown={(e) => e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.preventDefault(), say())}></textarea></label>
        <button type="button" class="b" class:p={!!line.trim()} disabled={!line.trim()} onclick={say}><Icon name="ai" size={14} />{t("Anzeige schreiben", "Write the ad")}</button>
      </div>
      <p class="or"><span>{t("oder selbst ausfüllen", "or fill it in yourself")}</span></p>
    {/if}
    <label class="field"><span>{t("Titel, für alle gemeint: Bäcker (m/w/d)", "Title, meant for everyone: Baker (m/f/d)")}</span><input bind:value={v.title} required data-first={job || quick ? undefined : ""} /></label>
    <label class="field"><span>{t("Stunden, mit Vollzeit oder Teilzeit", "Hours, with full time or part time")}</span><input bind:value={v.hours} placeholder={t("30 bis 40 Stunden, Frühschicht", "30 to 40 hours, early shift")} /></label>
    <fieldset class="pay">
      <legend>{t("Gehalt vor Steuern, von und bis", "Pay before tax, from and to")}</legend>
      <div class="range">
        <input class="in" inputmode="decimal" bind:value={from} aria-label={t("Von, in Euro", "From, in euros")} /><span aria-hidden="true">{t("bis", "to")}</span><input class="in" inputmode="decimal" bind:value={to} aria-label={t("Bis, in Euro", "To, in euros")} />
        <select class="in" bind:value={per} aria-label={t("Euro wofür", "Euros for what")}><option value="month">{t("Euro im Monat", "euros a month")}</option><option value="hour">{t("Euro in der Stunde", "euros an hour")}</option><option value="year">{t("Euro im Jahr", "euros a year")}</option></select>
      </div>
      {#if offer}<p class="says small tip">{t(`Wer hier dieselbe Arbeit macht, liegt etwa bei ${money(offer.payFrom!)} bis ${money(offer.payTo!)} ${offer.payPer === "hour" ? "in der Stunde" : "im Monat"}. Wer neu kommt, soll da hineinpassen.`, `Who does the same work here earns about ${money(offer.payFrom!)} to ${money(offer.payTo!)} ${offer.payPer === "hour" ? "an hour" : "a month"}. Whoever is new should fit in there.`)} <button type="button" class="lk" onclick={() => take(offer!)}>{t("Spanne nehmen", "Take this range")}</button></p>
      {:else}<p class="says small tip">{me.more.hr ? t("Vor dem ersten Gespräch sollte es jeder kennen, dann kommen auch die Richtigen.", "Everyone should know it before the first interview, then the right people come.") : t("Weißt du es nicht, lass es frei. Das Personal ergänzt es.", "If you do not know it, leave it empty. HR adds it.")}</p>{/if}
      <input class="in" bind:value={v.pay} aria-label={t("Was dazukommt", "What comes with it")} placeholder={t("plus Zuschläge in der Nacht", "plus extra pay at night")} />
    </fieldset>
    <div class="pair">
      <label class="field"><span>{t("Ab wann?", "From when?")}</span><input type="date" bind:value={v.start} /></label>
      <label class="field"><span>{t("Wie viele?", "How many?")}</span><input type="number" min="1" max="99" bind:value={v.seats} /></label>
    </div>
    <div class="pair">
      <label class="field"><span>{t("Ort, wie ihr ihn nennt", "Place, as you call it")}</span><input bind:value={v.place} placeholder={t("Berlin Kreuzberg", "Berlin Kreuzberg")} /></label>
      <label class="field"><span>{t("Bewerben bis, wenn es ein Ende gibt", "Apply by, if there is an end")}</span><input type="date" bind:value={v.until} /></label>
    </div>
    {#if elsewhere || (rules.value && !/\d{5}/.test(home))}
      <div class="pair">
        <label class="field"><span>{t("Straße und Hausnummer", "Street and number")}</span><input bind:value={v.street} oninput={() => (elsewhere = true)} /></label>
        <label class="field"><span>{t("Postleitzahl und Ort", "Postcode and town")}</span><input bind:value={v.town} oninput={() => (elsewhere = true)} placeholder="10999 Berlin" /></label>
      </div>
    {:else if home}<p class="says small">{t(`Adresse in der Anzeige: ${home}.`, `Address in the ad: ${home}.`)} <button type="button" class="lk" onclick={() => (elsewhere = true)}>{t("Woanders", "Somewhere else")}</button></p>{/if}
    <div class={me.more.hr ? "pair" : ""}>
      <label class="field"><span>{t("Team", "Team")}</span><input bind:value={v.team} /></label>
      {#if me.more.hr}<label class="field"><span>{t("Wer wählt aus?", "Who chooses?")}</span><select bind:value={v.lead}><option value="">{t("Personal", "HR")}</option>{#each staff.value?.people.filter((p) => p.stage === "here") ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>{/if}
    </div>
    <label class="field"><span>{t("Was braucht es wirklich? Eine Zeile je Punkt, höchstens fünf. Danach lese ich die Bewerbungen.", "What does it really need? One line each, five at most. I read the applications by these.")}</span><textarea rows="4" bind:value={v.needs}></textarea></label>
    <label class="field"><span>{t("Die Anzeige", "The ad")}</span><textarea class="ad" bind:value={v.words}></textarea></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="job" disabled={doing.now || !v.title.trim()}>{job || me.more.hr ? (job ? t("Speichern", "Save") : t("Als Entwurf anlegen", "Keep it as a draft")) : t("Ans Personal geben", "Hand it to HR")}</button>
    <button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .pay {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .pay legend {
    margin-bottom: 6px;
    padding: 0;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .range {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr) minmax(9.375rem, 1.4fr);
    align-items: center;
    gap: 10px;
  }
  @media (max-width: 32.5em) {
    .range {
      grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    }
    .range select {
      grid-column: 1 / -1;
    }
  }
  .ad {
    min-height: 240px !important;
  }
</style>
