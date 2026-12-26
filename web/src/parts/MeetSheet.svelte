<script lang="ts">
  // Times for an interview. A rule has found them and they are chosen already:
  // press one away, add another, send. What was agreed on the phone is one time
  // that holds at once.
  import { data, Doing, first, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Applicant } from "../api.ts";
  import Leaf from "./Leaf.svelte";
  import { kinds, lasts, parts, utc } from "./meet.ts";
  let { me, a, lead, onclose, ondone }: { me: Me; a: Applicant; lead?: { id: string; name: string }; onclose: () => void; ondone: () => void } = $props();
  // svelte-ignore state_referenced_locally
  const before = a.meet && !a.meet.over ? a.meet : undefined;
  let kind = $state(before?.kind ?? "here"), minutes = $state<number | undefined>(before?.minutes), who = $state(before?.who ?? "");
  // svelte-ignore state_referenced_locally
  let agreed = $state(false), mailed = $state(!!a.mail), place = $state<string>(), words = $state<string>(), subject = $state<string>();
  let off = $state.raw<string[]>([]), on = $state.raw<string[]>([]), own = $state(""), adding = $state(false);
  const look = data(() => api.findInterviewTimes({ id: a.id, kind, minutes, with: who || undefined }), ["meets", "absences", "shifts"]);
  const l = $derived(look.value);
  const zone = $derived(l?.zone ?? "UTC");
  const picked = $derived([...(l?.times ?? []).filter((x) => !off.includes(x)), ...on].sort());
  const shown = $derived([...new Set([...(l?.times ?? []), ...on])].sort());
  const more = $derived((l?.more ?? []).filter((x) => !shown.includes(x)));
  const chosen = $derived(agreed ? on : picked);
  const settled = (yes: boolean) => ((agreed = yes), (on = []), (own = ""), (mailed = !!a.mail));
  function turn(x: string) {
    if (picked.includes(x)) (off = [...off, x]), (on = on.filter((y) => y !== x));
    else (off = off.filter((y) => y !== x)), l?.times.includes(x) || (on = [...on, x]);
  }
  function add() {
    if (!own) return;
    const x = utc(own, zone);
    on = [...on.filter((y) => y !== x), x];
    own = "";
    adding = false;
  }
  const change = (k: string) => ((kind = k), (minutes = undefined), (place = undefined), (words = undefined), (off = on = []));
  const doing = new Doing();
  const send = () =>
    doing.do(async () => {
      const told = !mailed;
      await api.offerInterview({ id: a.id, kind, minutes: l!.minutes, with: l!.with, place: (place ?? l!.place) || undefined, times: chosen, agreed: agreed || undefined, told: told || undefined, subject: agreed ? undefined : subject, words: agreed ? undefined : words });
      if (told && !agreed) tell(t("Die Zeiten sind offen. Jetzt fehlt nur noch der Link.", "The times are open. Now only the link is missing."));
      else if (told) tell(t("Eingetragen. Der Kalendereintrag kommt per Mail zu dir.", "Entered. The calendar entry comes to you by mail."));
      else tell(agreed ? t("Steht. Die Bestätigung ist unterwegs.", "Set. The confirmation is on its way.") : t("Unterwegs. Sobald eine Zeit gewählt ist, hörst du von mir.", "On its way. As soon as a time is picked you hear from me."));
      ondone();
      onclose();
    }, true);
  const wants = $derived([parts(before?.state === "none" ? before.wants?.part : ""), before?.wants?.words ? `„${before.wants.words}“` : ""].filter(Boolean).join(". "));
  const lengths = $derived([...new Set([15, 30, 45, 60, 90, 120, 180, 240, 360, 480, l?.minutes ?? 60])].sort((x, y) => x - y));
</script>

<Sheet wide title={agreed ? t(`Termin mit ${first(a.name)}`, `A date with ${first(a.name)}`) : before ? t(`Neue Zeiten für ${first(a.name)}`, `New times for ${first(a.name)}`) : t(`${first(a.name)} kennenlernen`, `Meet ${first(a.name)}`)} {onclose}>
  <div class="stack">
    <div class="chips" role="group" aria-label={t("Was für ein Gespräch?", "What kind of interview?")}>{#each kinds() as [k, w] (k)}<button class="chip" class:sel={kind === k} aria-pressed={kind === k} onclick={() => change(k)}>{w}</button>{/each}</div>
    <div class="seg" role="radiogroup" aria-label={t("Steht der Termin schon?", "Is the date settled already?")}>
      <button type="button" role="radio" aria-checked={!agreed} onclick={() => settled(false)}>{t("Zeiten vorschlagen", "Suggest times")}</button>
      <button type="button" role="radio" aria-checked={agreed} onclick={() => settled(true)}>{t("Termin steht schon", "Date is settled")}</button>
    </div>
    {#if l?.note}<p class="says">{l.note}</p>{/if}
    {#if before?.state === "set"}<p class="says">{t(`Der Termin, der jetzt gilt, fällt damit aus. ${first(a.name)} erfährt es in der Mail.`, `The date that holds now is off with this. ${first(a.name)} hears it in the mail.`)}</p>{/if}
    {#if wants}<p class="says">{t(`${first(a.name)} wünscht sich: ${wants}`, `${first(a.name)} would like: ${wants}`)}</p>{/if}
    {#if look.fault}<Fault fault={look.fault} small again={look.again} />
    {:else if !l}<div class="wait tall"></div>
    {:else}
      {#if agreed}<label class="field"><span>{t("Wann trefft ihr euch?", "When do you meet?")}</span><input type="datetime-local" value={own} oninput={(e) => ((own = e.currentTarget.value), (on = own ? [utc(own, zone)] : []))} /></label>
      {:else}
      <div class="field">
        <span id="meet-times">{shown.length && l.late ? t("Diese Zeiten schlage ich vor", "I suggest these times") : shown.length ? t(`Diese Zeiten schlage ich vor, ${l.with === me.more.id ? "du bist" : `${first(l.name)} ist`} dann da`, `I suggest these times, ${l.with === me.more.id ? "you are" : `${first(l.name)} is`} there then`) : t("In den nächsten Wochen fand ich keine freie Zeit. Nimm eine eigene.", "I found no free time in the next weeks. Take one of your own.")}</span>
        <div class="times" role="group" aria-labelledby="meet-times" aria-busy={doing.now}>{#each shown as x (x)}<Leaf at={x} minutes={l.minutes} {zone} on={chosen.includes(x)} press={() => turn(x)} />{/each}</div>
        {#if l.late}<p class="mute small">{t("Das liegt außerhalb der Arbeitszeit, weil es so gewünscht ist.", "This is outside working hours, because it was asked for.")}</p>{/if}
      </div>
      <div class="acts">
        {#if !adding}<button class="b" onclick={() => (adding = true)}>{t("Andere Zeit", "Another time")}</button>{/if}
      </div>
      {#if adding}
        {#if more.length}<div class="times" role="group" aria-label={t("Weitere freie Zeiten", "More free times")}>{#each more as x (x)}<Leaf at={x} minutes={l.minutes} {zone} press={() => turn(x)} />{/each}</div>{/if}
        <form class="own" onsubmit={(e) => (e.preventDefault(), add())}><label class="field"><span>{t("Oder eine eigene", "Or one of your own")}</span><input type="datetime-local" bind:value={own} /></label><button class="b l" disabled={!own}>{t("Dazunehmen", "Add it")}</button></form>
      {/if}
      {/if}
      <div class="pair">
        <label class="field"><span>{t("Wie lange?", "How long?")}</span><select value={l.minutes} onchange={(e) => ((minutes = +e.currentTarget.value), (off = on = []))}>{#each lengths as n (n)}<option value={n}>{lasts(n)}</option>{/each}</select></label>
        {#if me.more.id !== lead?.id && lead}<label class="field"><span>{t("Mit wem?", "With whom?")}</span><select value={l.with} onchange={(e) => ((who = e.currentTarget.value), (off = on = []))}><option value={lead.id}>{lead.name}</option><option value={me.more.id}>{t("Mit mir", "With me")}</option></select></label>{/if}
      </div>
      {#if kind === "here" || kind === "trial"}<label class="field"><span>{t("Wo?", "Where?")}</span><input value={place ?? l.place} oninput={(e) => (place = e.currentTarget.value)} /></label>
      {:else if kind === "video"}<label class="field"><span>{t("Link zum Videogespräch", "Link of the video call")}</span><input type="url" placeholder="https://" value={place ?? l.place} oninput={(e) => (place = e.currentTarget.value)} /></label>
      {:else}<p class="says">{a.phone ? t(`Ihr ruft an unter ${a.phone}.`, `You call ${a.phone}.`) : t(`Die Nummer gibt ${first(a.name)} beim Aussuchen an.`, `${first(a.name)} gives the number when picking.`)}</p>{/if}
      {#if a.mail && !agreed}
        <details>
          <summary>{t("Die Mail dazu", "The mail with it")}</summary>
          <div class="stack in-mail">
            <label class="field"><span>{t("Betreff", "Subject")}</span><input value={subject ?? l.subject} oninput={(e) => (subject = e.currentTarget.value)} /></label>
            <label class="field"><span>{t("So beginnt sie", "How it begins")}</span><textarea value={words ?? l.words} oninput={(e) => (words = e.currentTarget.value)}></textarea></label>
            <p class="mute small">{t("Darunter stehen die Zeiten, der persönliche Link zum Aussuchen und dein Gruß.", "Below it stand the times, the private link to pick one and your goodbye.")}</p>
            <label class="check"><input type="checkbox" bind:checked={mailed} /><span>{t("Diese Mail schicken. Ohne sie gebt ihr den Link selbst weiter.", "Send this mail. Without it you pass the link on yourselves.")}</span></label>
          </div>
        </details>
      {/if}
      {#if !a.mail && !agreed}<p class="says">{t(`Von ${first(a.name)} habt ihr keine Mailadresse. Ich mache einen persönlichen Link daraus, den ihr weitergebt, zum Beispiel als Nachricht aufs Handy.`, `You have no mail address for ${first(a.name)}. I make a private link of it for you to pass on, as a message to their phone for example.`)}</p>{/if}
      {#if agreed && a.mail}<label class="check"><input type="checkbox" bind:checked={mailed} /><span>{t("Bestätigung mit Kalendereintrag schicken", "Send a confirmation with a calendar entry")}</span></label>{/if}
      {#if !agreed && mailed}<p class="mute small">{t("Ist eine Zeit gewählt, verschicke ich Bestätigung und Kalendereintrag und erinnere euch beide.", "Once a time is picked, I send the confirmation and the calendar entry and remind you both.")}</p>{/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}<button class="b p l" disabled={doing.now || !chosen.length || !l} onclick={send}>{agreed ? (mailed ? t("Eintragen und Bestätigung schicken", "Enter it and send the confirmation") : t("Termin eintragen", "Enter the date")) : !mailed ? t("Link dazu machen", "Make the link") : chosen.length === 1 ? t("Diese Zeit schicken", "Send this time") : t(`${chosen.length || ""} Zeiten schicken`.trim(), `Send ${chosen.length || ""} times`.replace("  ", " "))}</button><button class="b q l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/snippet}
</Sheet>

<style>
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip.sel {
    background: var(--ink);
    color: var(--bg-page);
  }
  .times {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 17.5rem), 1fr));
    gap: 8px;
  }
  .own {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 8px;
  }
  .own label {
    flex: 1 1 13.75rem;
  }
  .in-mail {
    margin-top: 12px;
  }
  textarea {
    min-height: 170px;
  }
  .tall {
    height: 240px;
  }
</style>
