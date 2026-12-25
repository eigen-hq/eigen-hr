<script lang="ts">
  // Somebody asks to be deleted. What nobody needs goes now, what a law asks
  // for stays and says until when, and they hear both. Nothing to look up.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, daysTo, Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  import { longDay } from "../words.ts";
  let { person, applicant, mailbox = "", onclose, ondone }: { person?: string; applicant?: string; mailbox?: string; onclose: () => void; ondone: (stays: boolean) => void } = $props();
  const look = data(() => api.lookAtForgetting({ person, applicant }));
  const f = $derived(look.value), n = $derived(first(f?.name ?? ""));
  let keep = $state<string[]>([]), answer = $state(true);
  const flip = (id: string) => (keep = keep.includes(id) ? keep.filter((x) => x !== id) : [...keep, id]);
  /** How far each day lies away, the furthest one being the whole line. */
  const far = $derived(Math.max(1, ...(f?.stays ?? []).map((x) => daysTo(x.until!))));
  const doing = new Doing();
  const drop = () =>
    doing.do(async () => {
      const wrote = answer && !!f?.mail;
      const did = await api.forgetPerson({ person, applicant, keep: keep.length ? keep : undefined, tell: wrote || undefined });
      tell(wrote ? t(`Gelöscht. ${n} bekommt die Antwort per Mail.`, `Deleted. ${n} gets the answer by mail.`) : t("Gelöscht.", "Deleted."));
      onclose();
      ondone(did.stays.length > 0);
    }, true);
</script>

<Sheet title={f ? t(`Daten von ${f.name} löschen`, `Delete the data of ${f.name}`) : t("Daten löschen", "Delete data")} {onclose}>
  {#if look.fault}<Fault fault={look.fault} />
  {:else if !f}<div class="wait tall"></div>
  {:else}
    <div class="stack">
      {#if f.first.length}<div class="before"><Icon name="clock" size={16} /><div><b>{t("Besser vorher erledigen", "Better done before")}</b>{#each f.first as x (x)}<p class="says small">{x}</p>{/each}</div></div>{/if}
      <section>
        <h3>{f.stays.length ? t("Das geht jetzt, für immer", "This goes now, for good") : t("Alles geht jetzt, für immer", "All of it goes now, for good")}</h3>
        <ul class="goes">{#each f.goes as x (x.what)}<li><Icon name="x" size={12} /><span>{x.what}</span>{#if x.count}<b>{x.count}</b>{/if}</li>{/each}</ul>
        {#if f.loose.length}
          <p class="says small">{t(`Dazu gehören diese Briefe und Dokumente. Nur was ihr für einen Streit noch braucht, darf bleiben. Eine Abmahnung muss nach dem Abschied sonst weg.`, `These letters and papers are among it. Only what you still need for a dispute may stay. A warning has to go after the farewell otherwise.`)}</p>
          <ul class="loose">{#each f.loose as x (x.id)}{@const on = keep.includes(x.id)}<li class:on><span class="mid"><b class="cut">{x.title}</b><small>{longDay(x.made)}</small></span><button class="b" aria-pressed={on} aria-label={on ? t(`${x.title}: doch löschen`, `${x.title}: delete after all`) : t(`${x.title}: behalten`, `${x.title}: keep`)} onclick={() => flip(x.id)}>{#if on}<Icon name="check" size={12} />{t("Bleibt", "Stays")}{:else}{t("Behalten", "Keep")}{/if}</button></li>{/each}</ul>
        {/if}
      </section>
      {#if f.stays.length}
        <section>
          <h3>{t("Das bleibt noch, weil ein Gesetz es verlangt", "This stays for now, because a law asks for it")}</h3>
          <ul class="stays">
            {#each f.stays as x (x.what)}
              <li><p><b>{x.what}</b><span>{t(`bis ${longDay(x.until!)}`, `until ${longDay(x.until!)}`)}</span></p><i style:width="{Math.max(3, (daysTo(x.until!) / far) * 100)}%"></i><small>{x.why}</small></li>
            {/each}
          </ul>
          <p class="says small">{t("Danach löscht es sich von selbst.", "After that it deletes itself.")}</p>
        </section>
      {/if}
      {#if mailbox}<p class="says small">{t(`Die Mails selbst liegen weiter im Postfach ${mailbox}. Lösch sie bitte auch dort.`, `The mails themselves stay in the mailbox ${mailbox}. Please delete them there too.`)}</p>{/if}
      {#if f.mail}
        {@const w = t(`${n} per Mail antworten`, `Answer ${n} by mail`)}
        <div class="sw-row"><div><b>{w}</b><small>{t(`An ${f.mail}: was gelöscht ist, was bleibt und warum. Wer darum bittet, muss binnen eines Monats Antwort bekommen.`, `To ${f.mail}: what is deleted, what stays and why. Whoever asks has to get an answer within a month.`)}</small></div><button class="sw" role="switch" aria-checked={answer} aria-label={w} onclick={() => (answer = !answer)}></button></div>
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
  {/if}
  {#snippet foot()}
    {#if f}<button class="b p l" disabled={doing.now} onclick={drop}>{t("Für immer löschen", "Delete for good")}</button>{/if}
    <button class="b q l" onclick={onclose}>{f ? t("Abbrechen", "Cancel") : t("Schließen", "Close")}</button>
  {/snippet}
</Sheet>

<style>
  .tall {
    height: 320px;
  }
  h3 {
    margin-bottom: 10px;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .before {
    display: flex;
    gap: 12px;
    padding: 14px;
    border-radius: var(--r-sm);
    background: var(--field);
  }
  .before :global(svg) {
    flex: none;
    margin-top: 3px;
    color: var(--warn);
  }
  .before p {
    margin-top: 4px;
  }
  .goes {
    display: grid;
    gap: 8px;
    margin-bottom: 14px;
  }
  .goes li {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .goes :global(svg) {
    flex: none;
    align-self: center;
    color: var(--mute);
  }
  .goes span {
    flex: 1;
  }
  .goes b {
    font-variant-numeric: tabular-nums;
  }
  .loose {
    margin-top: 8px;
  }
  .loose li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 0;
  }
  .loose .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  .loose li:not(.on) b {
    text-decoration: line-through;
    text-decoration-color: var(--mute);
  }
  .stays {
    display: grid;
    gap: 16px;
    margin-bottom: 12px;
  }
  .stays p {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 2px 14px;
  }
  .stays p span {
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  .stays i {
    display: block;
    height: 6px;
    margin: 7px 0 5px;
    border-radius: 3px;
    background: linear-gradient(90deg, var(--ink), color-mix(in oklch, var(--ink) 26%, transparent));
  }
  small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
    line-height: 1.45;
  }
  .sw-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 20px;
  }
</style>
