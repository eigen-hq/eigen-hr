<script lang="ts">
  // One job: who applied and what they say to what it needs, in their own
  // words and in the order they came. No grades and no ranking.
  import Icon from "@cell/ui/Icon.svelte";
  import { ago, data, Doing, t, talk, tell, titled, upload, when, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Prose from "@cell/app/Prose.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Applicant, type Job } from "../api.ts";
  import AdSheet from "../parts/AdSheet.svelte";
  import JobSheet from "../parts/JobSheet.svelte";
  import { moment, type Meet } from "../parts/meet.ts";
  import { told } from "../back.ts";
  import { iso, longDay, part, quoted } from "../words.ts";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const jobs = data(() => api.listJobs({}), ["jobs", "applicants"]);
  const people = data(() => api.listApplicants({ job: id }), ["applicants", "remarks", "meets"]);
  const j = $derived(jobs.value?.jobs.find((x) => x.id === id));
  titled(() => j?.title);
  const all = $derived(people.value?.applicants ?? []);
  const stages: [string, string][] = [["new", t("Neu", "New")], ["talk", t("Gespräch", "Interview")], ["offer", t("Angebot", "Offer")], ["hired", t("Eingestellt", "Hired")], ["no", t("Absage", "Turned down")]];
  const groups = $derived(stages.map(([k, w]) => ({ k, w, l: all.filter((a) => a.stage === k) })).filter((g) => g.l.length));
  let edit = $state(false), copying = $state(false), add = $state(false), name = $state(""), mail = $state(""), words = $state(""), files = $state.raw<File[]>([]);
  const doing = new Doing();
  const url = $derived(j ? `${location.origin}/join/${j.slug}` : "");
  const publish = () => doing.do(async () => (await api.openJob({ id }), told(t("Die Stelle ist online.", "The job is online."), () => api.closeJob({ id })), jobs.again()), true);
  const shut = () => doing.do(async () => (await api.closeJob({ id }), tell(t("Die Stelle ist nicht mehr online. Wer noch wartet, freut sich über eine Antwort.", "The job is no longer online. Whoever still waits is glad about an answer."), { undo: true }), jobs.again()), true);
  const refuse = () => doing.do(async () => (await api.closeJob({ id }), tell(t(`${j!.askedBy} bekommt eine Mail, dass ihr gerade niemanden dafür sucht.`, `${j!.askedBy} gets a mail that you are not looking for anyone just now.`), { undo: true }), jobs.again()), true);
  const waiting = $derived(!!j?.askedBy && !me.more.hr); // a lead who needs somebody: the yes comes from who looks after people
  const asks = (j: Job) => (!waiting ? t(`${j.askedBy} sucht jemanden`, `${j.askedBy} needs somebody`) : j.state === "closed" ? t("Dafür sucht ihr gerade niemanden", "You are not looking for anyone for this just now") : t("Deine Anzeige wartet auf ein Ja vom Personal", "Your ad waits for a yes from HR"));
  const from = (d: string) => (d <= iso(new Date()) ? t("ab sofort", "right away") : t(`ab ${longDay(d)}`, `from ${longDay(d)}`));
  const take = () =>
    doing.do(async () => {
      const ups = await Promise.all(files.map(async (f) => ({ id: String((await upload(f)).id), name: f.name })));
      await api.addApplicant({ job: id, name: name.trim(), mail: mail.trim() || undefined, words: words || undefined, files: ups });
      add = false;
      name = mail = words = "";
      files = [];
      people.again();
    }, true);
  const copy = () => navigator.clipboard.writeText(url).then(() => tell(t("Der Link ist kopiert.", "The link is copied.")));
  const dated = (m: Meet) => (m.state === "set" ? moment(m.at!, m.zone) : m.state === "none" ? t("Keine der Zeiten passt", "None of the times fits") : m.state === "off" ? t("Hat das Gespräch abgesagt", "Called the interview off") : m.still.length ? t(`Zeiten ${ago(m.sent)} angeboten`, `Times offered ${ago(m.sent)}`) : t("Keine Zeit mehr frei", "No time left"));
  const waits = (a: Applicant) => (a.wrote ? t(`Hat ${ago(a.wrote)} geantwortet`, `Answered ${ago(a.wrote)}`) : a.stage === "talk" && a.meet ? dated(a.meet) : a.stage === "talk" && a.talkAt ? t(`Gespräch ${when(a.talkAt)}`, `Interview ${when(a.talkAt)}`) : a.stage === "new" ? t(`Kam ${ago(a.came)}`, `Came ${ago(a.came)}`) : ago(a.moved));
</script>

<div class="page">
  {#if jobs.fault || people.fault}<Fault fault={(jobs.fault ?? people.fault)!} again={() => (jobs.again(), people.again())} />
  {:else if !jobs.value}<div class="wait tall"></div>
  {:else if !j}<Empty mood="think" title={t("Diese Stelle gibt es nicht mehr.", "This job is gone.")}><a class="b p l" href="/jobs">{t("Zu allen Stellen", "To all jobs")}</a></Empty>
  {:else}
    <header class="head headrow">
      <div>
        <p class="eyebrow"><a class="lk" href="/jobs">{t("Bewerbungen", "Hiring")}</a>{j.team ? `, ${j.team}` : ""}</p>
        <h1 class="headline">{j.title}</h1>
        <p class="lead">{j.state === "standing" ? t("Wer sich bewirbt, ohne eine Stelle zu nennen, steht hier. Passt jemand zu einer offenen Stelle, geht es in der Bewerbung mit einem Klick dorthin.", "Who applies without naming a job stands here. If someone fits an open job, one click in their application moves it there.") : [(j.seats ?? 1) > 1 && t(`${j.seats} Stellen`, `${j.seats} openings`), j.start && from(j.start), j.place, j.hours, j.pay].filter(Boolean).join(", ")}</p>
      </div>
      <div class="acts">
        {#if j.state === "open"}<button class="b l" onclick={copy}><Icon name="copy" size={14} />{t("Link kopieren", "Copy the link")}</button>{/if}
        <Menu label={t("Mehr", "More")} class="b l round" items={[
          ...(j.state === "standing" ? [] : [{ label: t("Stelle ändern", "Change the job"), press: () => (edit = true) }]),
          ...(j.state === "open" ? [{ label: t("Text für andere Börsen", "Text for other boards"), press: () => (copying = true), hint: t("Zum Beispiel für die Arbeitsagentur", "Such as the employment agency") }] : []),
          { label: t("Bewerbung aufnehmen, die anders kam", "Take in an application that came another way"), press: () => (add = true) },
          ...(j.state === "open" ? [{ label: t("Nicht mehr suchen", "Stop looking"), press: () => void shut() }] : []),
        ]}><Icon name="dots" size={16} /></Menu>
      </div>
    </header>

    {#if doing.fault && !add}<section class="card"><Fault fault={doing.fault} small /></section>{/if}
    {#if j.state !== "open" && j.state !== "standing"}
      <section class="card need pub">
        <div>
          <p class="t-title">{j.askedBy ? asks(j) : j.state === "closed" ? t("Diese Stelle ist geschlossen", "This job is closed") : j.notes?.length ? t("Vor dem Veröffentlichen kurz ansehen", "Have a quick look before publishing") : t("Bereit zum Veröffentlichen", "Ready to publish")}</p>
          {#each j.notes ?? [] as n, i (i)}<p class="says">{n.says}</p>{:else}<p class="says">{waiting ? t("Mit einem Ja von dort steht sie auf eurer Stellenseite. Du bekommst dann Bescheid.", "With a yes from there it stands on your jobs page. You then hear of it.") : t("Danach steht sie auf eurer Stellenseite, und jeder kann sich bewerben.", "It then stands on your jobs page, and anyone can apply.")}</p>{/each}
        </div>
        <div class="acts">
          {#if waiting}<button class="b l" onclick={() => (edit = true)}>{j.notes?.length ? t("Ergänzen", "Complete it") : t("Ändern", "Change it")}</button>
          {:else if j.notes?.length}<button class="b p l" onclick={() => (edit = true)}>{t("Ergänzen", "Complete it")}</button><button class="b l" disabled={doing.now} onclick={publish}>{t("Trotzdem veröffentlichen", "Publish anyway")}</button>
          {:else}<button class="b p l" disabled={doing.now} onclick={publish}>{j.state === "closed" ? t("Wieder suchen", "Look again") : t("Veröffentlichen", "Publish")}</button>{/if}
          {#if j.askedBy && !waiting && j.state === "draft"}<button class="b q l" disabled={doing.now} onclick={refuse}>{t("Gerade nicht", "Not now")}</button>{/if}
        </div>
      </section>
    {/if}

    {#if j.state === "open" && j.notes?.length}
      <section class="card pub">
        <div><p class="t-title">{t("So finden mehr Leute diese Stelle", "This way more people find the job")}</p>{#each j.notes as n, i (i)}<p class="says">{n.says}</p>{/each}</div>
        <div class="acts"><button class="b p l" onclick={() => (edit = true)}>{t("Ergänzen", "Complete it")}</button></div>
      </section>
    {/if}
    <div class="cols">
      <div class="stack">
        {#each groups as g (g.k)}
          <section class="card" class:quiet={g.k === "no"}>
            <h2 class="ct">{g.w}<span class="end">{g.l.length}</span></h2>
            <div class="rows">
              {#each g.l as a (a.id)}
                <a class="row ap" href="/applicants/{a.id}">
                  <Avatar name={a.name} size={40} />
                  <span class="mid">
                    <b>{a.name}</b><small>{waits(a)}</small>
                    {#if g.k === "new"}{@const q = a.read.find((r) => r.quote && !r.other)}{#if q}<span class="q">{quoted(q.quote!)}</span>{/if}{/if}
                  </span>
                  <Icon name="arrow" size={13} />
                </a>
              {/each}
            </div>
          </section>
        {:else}
          {#if people.value}<section class="card"><Empty mood="sleep" title={j.state === "open" ? t("Noch hat sich niemand beworben", "Nobody has applied yet") : t("Noch keine Bewerbungen", "No applications yet")} text={j.state === "open" ? t("Google findet die Anzeige von selbst. Teil den Link auch dort, wo die Richtigen ihn sehen: im Laden, in Gruppen, bei der Arbeitsagentur.", "Google finds the ad by itself. Share the link where the right people see it too: in the shop, in groups, with the employment agency.") : ""}>{#if j.state === "open"}<button class="b l" onclick={() => (copying = true)}>{t("Text für die Arbeitsagentur", "Text for the employment agency")}</button>{/if}</Empty></section>{/if}
        {/each}
      </div>
      {#if j.state !== "standing"}<section class="card ad">
        <h2 class="ct"><Icon name="files" />{t("Die Anzeige", "The ad")}{#if j.state === "open"}<a class="lk end" href={url} target="_blank">{t("Ansehen", "See it")}</a>{/if}</h2>
        {#if j.needs.length}<ul class="needs">{#each j.needs as n (n)}<li><Icon name="check" size={13} />{n}</li>{/each}</ul>{/if}
        {#if j.words}<Prose text={j.words} />{:else}<p class="mute">{t("Noch ohne Text.", "No text yet.")}</p><div class="acts"><button class="b l" onclick={() => talk.begin({ ref: `job/${id}`, label: j!.title }, t("Schreib die Anzeige dazu", "Write the ad for it"))}><Icon name="ai" size={14} />{t("Schreiben lassen", "Have it written")}</button></div>{/if}
      </section>{/if}
    </div>
  {/if}
</div>

{#if copying && j}<AdSheet id={j.id} onclose={() => (copying = false)} />{/if}
{#if edit && j}<JobSheet {me} job={j} onclose={() => (edit = false)} ondone={jobs.again} />{/if}
{#if add}
  <Sheet title={t("Eine Bewerbung aufnehmen", "Take in an application")} onclose={() => (add = false)}>
    <div class="stack">
      <p class="says">{t("Kam sie per Mail, auf Papier oder über jemanden im Team? Leg sie hier ab, dann lese ich sie wie die anderen.", "Did it come by mail, on paper or through someone here? Put it here and I read it like the others.")}</p>
      <label class="field"><span>{t("Name", "Name")}</span><input bind:value={name} data-first /></label>
      <label class="field"><span>{t("Mailadresse", "Mail address")}</span><input type="email" bind:value={mail} /></label>
      <label class="field"><span>{t("Was steht darin?", "What does it say?")}</span><textarea bind:value={words}></textarea></label>
      <label class="b l file"><Icon name="clip" size={14} />{files.length ? files.map((f) => f.name).join(", ") : t("Dateien dazu", "Add files")}<input type="file" class="vh" multiple accept=".pdf,.docx,.odt,.txt" onchange={(e) => (files = [...(e.currentTarget.files ?? [])])} /></label>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#snippet foot()}<button class="b p l" disabled={doing.now || !name.trim()} onclick={take}>{t("Aufnehmen", "Take it in")}</button><button class="b q l" onclick={() => (add = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .tall {
    height: 420px;
  }
  .pub {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 14px 24px;
  }
  .pub > div:first-child {
    flex: 1 1 21.25rem;
  }
  .quiet {
    opacity: 0.7;
  }
  .ap {
    align-items: flex-start;
    padding-block: 12px;
  }
  .ap .mid {
    display: grid;
    gap: 2px;
  }
  .ap > :global(svg) {
    margin-top: 14px;
    color: var(--mute);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .q {
    margin-top: 4px;
    color: var(--t2);
    line-height: 1.45;
  }
  .needs {
    display: grid;
    gap: 8px;
    margin-bottom: 18px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  .needs li {
    display: flex;
    gap: 9px;
  }
  .needs :global(svg) {
    margin-top: 3px;
  }
  .ad {
    line-height: 1.55;
  }
  .file {
    justify-self: start;
    max-width: 100%;
    cursor: pointer;
  }
</style>
