<script lang="ts">
  // The jobs to fill, and where everyone who applied stands.
  import Icon from "@cell/ui/Icon.svelte";
  import { ago, at, data, day, Doing, go, list, t, talk, tell, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Job } from "../api.ts";
  import JobSheet from "../parts/JobSheet.svelte";
  import { longDay } from "../words.ts";
  let { me }: { me: Me } = $props();
  const jobs = data(() => api.listJobs({}), ["jobs", "applicants"]);
  const all = $derived(jobs.value?.jobs ?? []);
  const open = $derived(all.filter((j) => j.state === "open")), standing = $derived(all.filter((j) => j.state === "standing" && Object.values(j.stages ?? {}).some(Boolean))), drafts = $derived(all.filter((j) => j.state === "draft")), closed = $derived(all.filter((j) => j.state === "closed"));
  const fresh = $derived(all.reduce((a, j) => a + (j.stages?.new ?? 0), 0));
  let making = $state(at.query.has("new"));
  const mail = data(async () => (me.more.hr ? api.getJobMail({}) : undefined), ["mailboxes", "applicants"]);
  const boxes = $derived(mail.value?.mailboxes ?? []), left = $derived(mail.value?.left ?? []);
  const doing = new Doing();
  const take = (id: string) =>
    doing.do(async () => {
      const a = await api.takeMail({ id });
      tell(t(`${a.name} steht jetzt bei den Bewerbungen.`, `${a.name} is among the applications now.`), { button: { label: t("Ansehen", "See it"), press: () => go("/applicants/" + a.id) } });
      mail.again();
      jobs.again();
    });
  let box = $state("jobs"), asked = $state("");
  const connect = () =>
    doing.do(async () => {
      const out = await api.connectJobMail({ name: box });
      if (out.asked) return void (asked = out.address);
      tell(t(`${out.address} ist verbunden. Ich sehe ab jetzt alle zwei Minuten nach.`, `${out.address} is connected. I look every two minutes from now on.`));
      mail.again();
    });
  const short = (at: string) => { const d = day(at); return d === t("heute", "today") || d === t("gestern", "yesterday") ? d : longDay(at.slice(0, 10)); };
  const some = (l: string[]) => (l.length < 4 ? list(l) : t(`${l[0]}, ${l[1]} und ${l.length - 2} weitere`, `${l[0]}, ${l[1]} and ${l.length - 2} more`));
  const stages: [string, string][] = [["new", t("neu", "new")], ["talk", t("im Gespräch", "to interview")], ["offer", t("mit Angebot", "with an offer")]];
</script>

{#snippet tile(j: Job)}
  <a class="card job" href="/jobs/{j.id}">
    <div><p class="t-title">{j.title}</p><p class="t2 small">{[j.place, j.hours, j.pay].filter(Boolean).join(", ")}</p></div>
    {#if j.state === "draft"}<p class="says small">{j.askedBy ? (me.more.hr ? t(`${j.askedBy} sucht jemanden und wartet auf dein Ja.`, `${j.askedBy} needs somebody and waits for your yes.`) : t("Wartet auf ein Ja vom Personal.", "Waits for a yes from HR.")) : t("Noch nicht veröffentlicht.", "Not published yet.")}{#if j.notes?.length}{" "}{t("Ein Hinweis dazu wartet.", "There is a note on it.")}{/if}</p>
    {:else}
      <div class="st">{#each stages as [k, w] (k)}<span class:zero={!j.stages?.[k]}><b>{j.stages?.[k] ?? 0}</b><small>{w}</small></span>{/each}</div>
      {#if j.new?.length}<div class="who"><span class="faces">{#each j.new.slice(0, 5) as n (n)}<Avatar name={n} size={28} />{/each}</span><p class="says small">{j.new.length === 1 ? t(`${j.new[0]} wartet seit ${short(j.since!)} auf eine Antwort`, `${j.new[0]} has been waiting for an answer since ${short(j.since!)}`) : t(`${some(j.new)} warten auf eine Antwort, am längsten seit ${short(j.since!)}`, `${some(j.new)} are waiting for an answer, the longest since ${short(j.since!)}`)}</p></div>{/if}
      {#if j.state === "standing"}<p class="mute small">{t("Wer sich ohne eine bestimmte Stelle bewirbt", "Who applies without a certain job")}</p>{:else if j.opened}<p class="mute small">{t(`Online seit ${day(j.opened)}`, `Online since ${day(j.opened)}`)}</p>{/if}
    {/if}
  </a>
{/snippet}

<div class="page">
  <header class="head headrow">
    <div>
      <p class="eyebrow">{t("Bewerbungen", "Hiring")}</p>
      <h1 class="headline">{!jobs.value ? " " : !open.length ? t("Gerade sucht ihr niemanden.", "You are not looking for anyone.") : fresh ? (fresh === 1 ? t("Eine Bewerbung ist neu.", "One application is new.") : t(`${fresh} Bewerbungen sind neu.`, `${fresh} applications are new.`)) : t("Alle haben eine Antwort.", "Everyone has an answer.")}</h1>
    </div>
    {#if me.more.hr || me.more.lead}
      <div class="acts">
        <button class="b l" onclick={() => talk.begin(undefined, t("Schreib eine Stelle aus für ", "Write a job ad for "))}><Icon name="ai" size={14} />{t("Schreiben lassen", "Have it written")}</button>
        <button class="b p l" onclick={() => (making = true)}><Icon name="plus" size={14} />{t("Neue Stelle", "New job")}</button>
      </div>
    {/if}
  </header>
  {#if jobs.fault}<Fault fault={jobs.fault} again={jobs.again} />
  {:else if !jobs.value}<div class="grid2"><div class="wait tall"></div><div class="wait tall"></div></div>
  {:else if !all.length}
    <section class="card"><Empty mood="think" title={t("Wen braucht ihr?", "Who do you need?")} text={t("Sag in einem Satz, wen ihr sucht. Ich schreibe die Anzeige, du liest sie und veröffentlichst sie. Bewerbungen kommen dann hierher.", "Say in one sentence who you are looking for. I write the ad, you read and publish it. Applications come here.")}><button class="b p l" onclick={() => talk.begin(undefined, t("Wir suchen ", "We are looking for "))}>{t("Erzählen", "Tell me")}</button></Empty></section>
  {:else}
    <div class="grid2">{#each [...open, ...standing, ...drafts] as j (j.id)}{@render tile(j)}{/each}</div>
    {#if closed.length}<details class="card"><summary>{t(`${closed.length} geschlossen`, `${closed.length} closed`)}</summary><div class="rows gap">{#each closed as j (j.id)}<a class="row" href="/jobs/{j.id}"><span class="mid">{j.title}</span></a>{/each}</div></details>{/if}
    {#if open.length}<p class="mute small"><a class="lk" href="/join" target="_blank">{t("So sehen es Bewerber", "What applicants see")}</a></p>{/if}
  {/if}
  {#if jobs.value && (boxes.length || mail.value?.domain)}
    <section class="card mail">
      <h2 class="ct"><Icon name="mail" />{t("Bewerbungen per Mail", "Applications by mail")}</h2>
      {#each boxes as b (b.address)}
        <p class="says">{t(`Was an ${b.address} kommt, lese ich und nehme Bewerbungen von selbst auf. Auch die Antworten landen hier.`, `I read what comes to ${b.address} and take applications in by myself. Answers land here too.`)}</p>
        {#if b.fault}<p class="says">{b.fault} {t("Ich versuche es alle zwei Minuten wieder.", "I try again every two minutes.")}</p>{:else if b.readAt}<p class="mute small">{t(`Zuletzt nachgesehen ${ago(b.readAt)}.`, `Last looked ${ago(b.readAt)}.`)}</p>{/if}
      {:else}
        <p class="says">{t(`Gib mir ein Postfach, etwa jobs@${mail.value?.domain}. Bewerbungen, die dort ankommen, nehme ich von selbst auf, und eure Antworten gehen von derselben Adresse hinaus.`, `Give me a mailbox, such as jobs@${mail.value?.domain}. I take in the applications that arrive there by myself, and your answers go out from the same address.`)}</p>
        {#if asked}<p class="says" role="status">{t(`Ich habe gefragt, wer eure IT betreut. Sobald ${asked} verbunden ist, geht es hier von selbst los.`, `I asked who looks after your IT. As soon as ${asked} is connected, it starts here by itself.`)}</p>
        {:else}
          <form class="acts" onsubmit={(e) => (e.preventDefault(), connect())}>
            <span class="in at"><input bind:value={box} aria-label={t("Name des Postfachs", "Name of the mailbox")} autocapitalize="off" autocomplete="off" spellcheck="false" required /><span>@{mail.value?.domain}</span></span>
            <button class="b p l" disabled={doing.now}>{me.person.admin ? t("Verbinden", "Connect") : t("Darum bitten", "Ask for it")}</button>
          </form>
          {#if !me.person.admin}<p class="mute small">{t("Verbinden darf es, wer eure IT betreut. Ich schreibe hin.", "Who looks after your IT may connect it. I write to them.")}</p>{/if}
        {/if}
      {/each}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      {#if left.length}
        <details>
          <summary>{left.length === 1 ? t("Eine Mail hielt ich nicht für eine Bewerbung", "One mail I took for no application") : t(`${left.length} Mails hielt ich nicht für Bewerbungen`, `${left.length} mails I took for no application`)}</summary>
          <ul class="left">{#each left as l (l.id)}<li><div><b>{l.subject || t("Ohne Betreff", "No subject")}</b><small>{l.name || l.mail}, {ago(l.at)}</small></div><button class="b" disabled={doing.now} onclick={() => take(l.id)}>{t("Doch eine Bewerbung", "It is one")}</button></li>{/each}</ul>
        </details>
      {/if}
    </section>
  {/if}
</div>
{#if making}<JobSheet {me} onclose={() => (making = false)} ondone={(j) => go("/jobs/" + j.id)} />{/if}

<style>
  .tall {
    height: 200px;
  }
  .job {
    display: grid;
    gap: 18px;
  }
  .st {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 12px;
  }
  .st span {
    display: grid;
  }
  .st b {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.1;
  }
  .st small {
    color: var(--t2);
  }
  .who {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .faces {
    display: flex;
    flex: none;
    gap: 4px;
  }
  .zero b {
    color: var(--mute);
  }
  .gap {
    margin-top: 10px;
  }
  .mail {
    display: grid;
    gap: 6px;
  }
  .mail details {
    margin-top: 8px;
  }
  .at {
    display: flex;
    flex: 0 1 21.25rem;
    align-items: center;
    padding-block: 0;
  }
  .at input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    outline: none;
  }
  .at span {
    overflow: hidden;
    color: var(--t2);
    text-overflow: ellipsis;
  }
  .left {
    display: grid;
    gap: 14px;
    margin-top: 14px;
  }
  .left li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
  }
  .left div {
    display: grid;
    flex: 1 1 13.75rem;
    min-width: 0;
  }
  .left b {
    font-weight: 500;
  }
  .left small {
    color: var(--mute);
  }
</style>
