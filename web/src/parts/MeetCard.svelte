<script lang="ts">
  // Where the date for an interview stands: set, waiting for the applicant, or
  // back here because no time fits.
  import Icon from "@cell/ui/Icon.svelte";
  import { ago, data, day, Doing, first, t, talk, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Applicant } from "../api.ts";
  import { done } from "../said.ts";
  import Leaf from "./Leaf.svelte";
  import { lasts, parts, placed, type Meet } from "./meet.ts";
  let { a, m, again, onnew, onoff }: { a: Applicant; m: Meet; again: () => void; onnew: () => void; onoff: () => void } = $props();
  const doing = new Doing();
  const name = $derived(first(a.name)), dead = $derived(m.state === "open" && !m.still.length);
  const waited = $derived(Math.floor((Date.now() - new Date(m.sent).getTime()) / 864e5));
  const remind = () => doing.do(async () => (await api.remindInterview({ id: a.id }), done("remindInterview", t("Die Erinnerung ist unterwegs.", "The reminder is on its way.")), again()));
  // Fetched beforehand: a browser only copies right at the press.
  const link = data(async () => (m.state === "open" ? (await api.getInterviewLink({ id: a.id })).url : ""), []);
  const copy = () => navigator.clipboard.writeText(link.value!).then(() => tell(t(`Der Link ist kopiert. Er gehört nur ${name}.`, `The link is copied. It is for ${name} alone.`)));
  const close = () => doing.do(async () => (await api.moveApplicant({ id: a.id, stage: "no" }), tell(t("Abgeschlossen.", "Closed."), { undo: true }), again()));
  const ask = () => talk.begin({ ref: `applicant/${a.id}`, label: a.name }, t("Welche Fragen passen ins Gespräch?", "What should we ask in the interview?"));
  const title = $derived(
    m.over ? (m.kind === "trial" ? t("Der Probetag war", "The trial day was") : t("Euer Gespräch war", "Your interview was"))
    : m.state === "set" ? (m.kind === "trial" ? t("Probearbeiten", "Trial day") : t("Euer Gespräch", "Your interview"))
    : m.state === "none" ? t(`${name} passt keine der Zeiten`, `None of the times fits ${name}`)
    : m.state === "off" ? t(`${name} hat abgesagt`, `${name} called it off`)
    : dead ? t("Keine Zeit mehr frei", "No time left") : t(`${name} sucht sich eine Zeit aus`, `${name} picks a time`),
  );
</script>

<section class="card" class:need={m.away || dead || m.state === "none" || m.state === "off"}>
  <h2 class="ct"><Icon name="calendar" />{title}{#if m.state === "open"}<span class="end">{ago(m.sent)}</span>{/if}</h2>
  {#if m.state === "set"}
    <div class="set">
      <div class="one"><Leaf at={m.at!} minutes={m.minutes} zone={m.zone} /></div>
      <dl><dt class="vh">{t("Wo", "Where")}</dt><dd>{#if m.kind === "video"}<a class="lk" href={m.place} target="_blank" rel="noreferrer">{t("Zum Videogespräch", "Join the video call")}</a>{:else if m.kind === "phone" && a.phone}<a class="lk" href="tel:{a.phone}">{a.phone}</a>{:else}{placed(m, a.phone)}{/if}</dd><dt class="vh">{t("Mit wem", "With whom")}</dt><dd>{t("mit", "with")} {m.name}, {lasts(m.minutes)}</dd></dl>
    </div>
    {#if m.away}<p class="says gap">{t(`${first(m.name)} ist dann nicht da. Biete neue Zeiten an, ${name} erfährt es in derselben Mail.`, `${first(m.name)} is away then. Offer new times, ${name} hears of it in the same mail.`)}</p>
    {:else if !m.over}<p class="mute small gap">{t("Der Termin steht in beiden Kalendern. Am Tag davor erinnere ich noch einmal.", "The date is in both calendars. I remind you once more the day before.")}</p>{/if}
    <div class="acts gap">
      {#if m.away}<button class="b p l" onclick={onnew}>{t("Neue Zeiten ansehen", "See new times")}</button>
      {:else if !m.over}<button class="b l" onclick={ask}><Icon name="ai" size={14} />{t("Fragen vorbereiten", "Prepare questions")}</button><button class="b l" onclick={onnew}>{t("Verschieben", "Move it")}</button>{/if}
      {#if m.over}<button class="b l" onclick={onnew}>{m.kind === "trial" ? t("Noch einmal treffen", "Meet once more") : t("Zum Probearbeiten einladen", "Invite to a trial day")}</button>
      {:else}<button class="b q l" onclick={onoff}>{t("Termin absagen", "Call it off")}</button>{/if}
    </div>
  {:else}
    {#if m.wants?.words}<p class="letter">{t(`„${m.wants.words}“`, `“${m.wants.words}”`)}</p>{/if}
    {#if m.state === "none"}<p class="says gap">{[parts(m.wants?.part), m.wants?.from ? t(`ab ${day(m.wants.from)}`, `from ${day(m.wants.from)}`) : ""].filter(Boolean).length ? t(`Gut wäre: ${[parts(m.wants?.part), m.wants?.from ? `ab ${day(m.wants.from)}` : ""].filter(Boolean).join(", ")}. Ich habe danach gesucht.`, `This would work: ${[parts(m.wants?.part), m.wants?.from ? `from ${day(m.wants.from)}` : ""].filter(Boolean).join(", ")}. I looked for that.`) : t("Ich habe neue herausgesucht.", "I looked for new ones.")}</p>
    {:else if m.state === "off"}{#if !m.wants?.words}<p class="says">{t("Ein Grund steht nicht dabei, das ist in Ordnung.", "There is no reason with it, and that is fine.")}</p>{/if}
    {:else}
      <div class="times">{#each m.times as x (x)}<Leaf at={x} minutes={m.minutes} zone={m.zone} gone={!m.still.includes(x)} />{/each}</div>
      <p class="mute small gap">{dead ? t(`Sie sind vorbei oder vergeben, und ${name} hat keine ausgesucht.`, `They have passed or are taken, and ${name} picked none.`) : m.reminded ? t(`Erinnert ${ago(m.reminded)}. Sobald eine Zeit gewählt ist, hörst du von mir.`, `Reminded ${ago(m.reminded)}. As soon as a time is picked you hear from me.`) : `${a.mail ? "" : t(`Gib ${name} den Link, zum Beispiel als Nachricht aufs Handy. `, `Pass the link on to ${name}, as a message to their phone for example. `)}${t("Sobald eine Zeit gewählt ist, hörst du von mir.", "As soon as a time is picked you hear from me.")}`}</p>
    {/if}
    <div class="acts gap">
      {#if m.state === "none" || dead}<button class="b p l" onclick={onnew}>{t("Neue Zeiten ansehen", "See new times")}</button>
      {:else if m.state === "open"}
        {#if !a.mail}<button class="b p l" disabled={!link.value} onclick={copy}><Icon name="copy" size={14} />{t("Link kopieren", "Copy the link")}</button>
        {:else if waited >= 3 && !m.reminded}<button class="b p l" disabled={doing.now} onclick={remind}>{t("Freundlich erinnern", "Send a friendly reminder")}</button>{/if}
        <button class="b l" onclick={onnew}>{t("Andere Zeiten anbieten", "Offer other times")}</button>
        {#if a.mail}<button class="b q l" disabled={!link.value} onclick={copy}>{t("Link kopieren", "Copy the link")}</button>{/if}
      {:else}<button class="b p l" disabled={doing.now} onclick={close}>{t("Bewerbung abschließen", "Close the application")}</button><button class="b l" onclick={onnew}>{t("Doch neue Zeiten anbieten", "Offer new times all the same")}</button>{/if}
    </div>
  {/if}
  {#if doing.fault}<div class="gap"><Fault fault={doing.fault} small /></div>{/if}
</section>

<style>
  .set {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 24px;
  }
  .one {
    flex: 0 1 240px;
  }
  dl {
    display: grid;
    flex: 1 1 200px;
    gap: 4px;
    margin: 0;
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  dd + dt + dd {
    color: var(--t2);
  }
  .times {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 200px), 1fr));
    gap: 8px;
  }
  .gap {
    margin-top: 14px;
  }
  .letter {
    max-width: 68ch;
    line-height: 1.6;
    overflow-wrap: anywhere;
  }
</style>
