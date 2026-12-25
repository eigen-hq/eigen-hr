<script lang="ts">
  import { at, cards, data, go, t, talk, things, type Area, type Hit, type Me } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Frame from "@cell/app/Frame.svelte";
  import Start from "@cell/app/Start.svelte";
  import { api } from "./api.ts";
  import Plain from "./parts/Plain.svelte";
  import MailCard from "./parts/MailCard.svelte";
  import ApplicantPage from "./pages/Applicant.svelte";
  import Confirmation from "./pages/Confirmation.svelte";
  import Job from "./pages/Job.svelte";
  import Jobs from "./pages/Jobs.svelte";
  import Leave from "./pages/Leave.svelte";
  import Paper from "./pages/Paper.svelte";
  import Payroll from "./pages/Payroll.svelte";
  import Raise from "./pages/Raise.svelte";
  import Payslip from "./pages/Payslip.svelte";
  import People from "./pages/People.svelte";
  import Person from "./pages/Person.svelte";
  import Settings from "./pages/Settings.svelte";
  import Team from "./pages/Team.svelte";
  import Time from "./pages/Time.svelte";
  import Today from "./pages/Today.svelte";

  things((ref) => {
    const [kind, id] = ref.split("/");
    return { person: `/people/${id}`, paper: `/papers/${id}`, job: `/jobs/${id}`, applicant: `/applicants/${id}`, month: `/payroll/${id}`, payslip: `/payslips/${id}`, confirmation: `/confirmations/${id}`, project: "/time", leave: "/leave" }[kind ?? ""];
  });
  const plain = { card: Plain };
  cards({
    askLeave: { ...plain, yes: { de: "Ja, eintragen", en: "Yes, enter it" } },
    decideLeave: plain,
    saySick: { ...plain, yes: { de: "Krank melden", en: "Say I am ill" } },
    hirePerson: { ...plain, yes: { de: "Einstellen", en: "Hire" } },
    hireApplicant: { ...plain, yes: { de: "Einstellen", en: "Hire" } },
    changePerson: plain,
    setTerms: plain,
    endJob: { ...plain, yes: { de: "Austritt eintragen", en: "Enter that they leave" } },
    tellDay: plain,
    keepPaper: plain,
    keepJob: plain,
    keepRules: plain,
    moveApplicant: plain,
    keepExtra: plain,
    sendPaper: { ...plain, yes: { de: "Schicken", en: "Send" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    openJob: { ...plain, yes: { de: "Veröffentlichen", en: "Publish" }, did: { de: "Die Stelle ist online.", en: "The job is online." } },
    mailApplicant: { card: MailCard, yes: { de: "Senden", en: "Send" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    nameHR: { ...plain, yes: { de: "Ja, sie dürfen das", en: "Yes, they may" }, did: { de: "Gilt ab jetzt.", en: "Holds from now on." } },
    namePayroll: { ...plain, yes: { de: "Ja, dorthin", en: "Yes, there" }, did: { de: "Gilt ab jetzt.", en: "Holds from now on." } },
    openAccount: { ...plain, yes: { de: "Anlegen und einladen", en: "Create and invite" } },
    closeAccount: { ...plain, yes: { de: "Schließen", en: "Close it" } },
    handOverMonth: { ...plain, yes: { de: "Übergeben", en: "Hand over" }, did: { de: "Der Monat ist beim Lohn.", en: "The month is with the payroll." } },
    handOutPayslips: { ...plain, yes: { de: "Austeilen", en: "Hand out" }, did: { de: "Verteilt.", en: "Handed out." } },
    askForConfirmation: { ...plain, yes: { de: "Ja, anfragen", en: "Yes, ask for it" } },
    handOutConfirmation: { ...plain, yes: { de: "Bestätigen und aushändigen", en: "Confirm and hand out" }, did: { de: "Ausgehändigt.", en: "Handed out." } },
    raisePay: { ...plain, yes: { de: "Anheben", en: "Raise it" }, did: { de: "Angehoben. Die Briefe liegen bereit.", en: "Raised. The letters are ready." } },
    handOutRaises: { ...plain, yes: { de: "Austeilen", en: "Hand out" }, did: { de: "Verteilt.", en: "Handed out." } },
    askPayrollOffice: { ...plain, yes: { de: "Fragen", en: "Ask" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    deleteApplicant: { ...plain, yes: { de: "Für immer löschen", en: "Delete for good" } },
  });

  async function find(q: string): Promise<Hit[]> {
    const s = q.toLowerCase(), has = (...x: (string | undefined)[]) => x.some((v) => v?.toLowerCase().includes(s));
    const [staff, jobs] = await Promise.all([api.listStaff({}), api.listJobs({}).catch(() => ({ jobs: [] }))]);
    return [
      ...staff.people.filter((p) => has(p.name, p.title, p.team)).map((p) => ({ href: `/people/${p.id}`, title: p.name, sub: [p.title, p.team].filter(Boolean).join(", ") })),
      ...jobs.jobs.filter((j) => has(j.title, j.team)).map((j) => ({ href: `/jobs/${j.id}`, title: j.title, sub: t("Stelle", "Job"), icon: "search" as const })),
    ].slice(0, 7);
  }

  const parts = $derived(at.path.split("/").filter(Boolean));
  // What "this" is when someone asks the agent from a page.
  $effect(() => {
    const [a, b] = parts;
    talk.ref = !b || b === "me" ? "" : a === "people" ? `person/${b}` : a === "papers" ? `paper/${b}` : a === "jobs" ? `job/${b}` : a === "applicants" ? `applicant/${b}` : a === "payroll" && b !== "raise" ? `month/${b}` : "";
  });

  const areas = (me: Me, waits: number): Area[] => [
    { href: "/", label: t("Heute", "Today"), icon: "sun", count: waits || undefined },
    { href: "/time", label: t("Zeit", "Time"), icon: "clock" },
    { href: "/leave", label: t("Urlaub", "Time off"), icon: "calendar" },
    { href: "/people", label: t("Menschen", "People"), icon: "team" },
    ...(me.more.hr || me.more.lead ? [{ href: "/jobs", label: t("Bewerbungen", "Hiring"), icon: "chat" as const }] : []),
    ...(me.more.hr ? [{ href: "/payroll", label: t("Lohn", "Payroll"), icon: "card" as const }] : []),
  ];
  const on = (a: Area) => {
    const p = "/" + (parts[0] ?? "");
    const home: Record<string, string> = { "/": "/", "/time": "/time", "/leave": "/leave", "/team": "/leave", "/people": "/people", "/me": "/people", "/papers": "/people", "/payslips": "/people", "/confirmations": "/people", "/jobs": "/jobs", "/applicants": "/jobs", "/payroll": "/payroll" };
    return home[p] === a.href;
  };
  const tabs = $derived(
    parts[0] === "leave" || parts[0] === "team"
      ? [{ href: "/leave", label: t("Mein Urlaub", "My time off") }, { href: "/team", label: t("Wer ist da", "Who is here") }]
      : (parts[0] === "people" && !parts[1]) || parts[0] === "me"
        ? [{ href: "/people", label: t("Alle", "Everyone") }, { href: "/me", label: t("Meine Akte", "My file") }]
        : [],
  );
  const ideas = (me: Me) =>
    me.more.hr
      ? [t("Wer hat nächste Woche Urlaub?", "Who is off next week?"), t("Nele fängt am 4. Januar an, ist alles bereit?", "Nele starts on 4 January, is everything ready?"), t("Schreib eine Stelle für den Laden aus", "Write a job ad for the shop"), t("Was fehlt noch für den Lohn?", "What is still missing for the payroll?")]
      : [t("Ich bin krank", "I am ill"), t("Ich möchte Anfang Februar eine Woche frei", "I would like a week off in early February"), t("Gestern war ich bis 17 Uhr da", "Yesterday I was here until 5 pm"), t("Wie viel Urlaub habe ich noch?", "How much leave do I have left?"), t("Ich brauche eine Bescheinigung für meinen Vermieter", "I need a confirmation for my landlord")];

  const today = data(() => api.getToday({}), ["people", "absences", "days", "papers", "steps", "applicants", "jobs", "months", "payslips", "confirmations", "questions", "settings", "terms", "proposal", "notes"]);
</script>

<Start>
  {#snippet children(me)}
    <Frame title="HR" {me} areas={areas(me, today.value?.waits.length ?? 0)} {tabs} {on} {find} ideas={ideas(me)}>
      {#key parts.slice(0, 2).join("/")}
        {#if !parts.length}<Today {me} {today} />
        {:else if parts[0] === "time"}<Time {me} person={at.query.get("person") ?? undefined} />
        {:else if parts[0] === "leave"}<Leave {me} />
        {:else if parts[0] === "team"}<Team {me} />
        {:else if parts[0] === "me"}<Person {me} id={me.more.id} view={parts[1]} />
        {:else if parts[0] === "people" && parts[1]}<Person {me} id={parts[1] === "me" ? me.more.id : parts[1]} view={parts[2]} />
        {:else if parts[0] === "people"}<People {me} />
        {:else if parts[0] === "papers" && parts[1]}<Paper {me} id={parts[1]} />
        {:else if parts[0] === "payslips" && parts[1]}<Payslip {me} id={parts[1]} />
        {:else if parts[0] === "confirmations" && parts[1]}<Confirmation {me} id={parts[1]} />
        {:else if parts[0] === "jobs" && parts[1]}<Job {me} id={parts[1]} />
        {:else if parts[0] === "jobs"}<Jobs {me} />
        {:else if parts[0] === "applicants" && parts[1]}<ApplicantPage {me} id={parts[1]} />
        {:else if parts[0] === "payroll" && parts[1] === "raise" && me.more.hr}<Raise />
        {:else if parts[0] === "payroll"}<Payroll {me} month={parts[1]} />
        {:else if parts[0] === "settings"}<Settings {me} />
        {:else}
          <div class="page"><Empty mood="think" title={t("Diese Seite gibt es nicht.", "This page does not exist.")} text={t("Vielleicht ist der Link alt.", "The link may be old.")}><button class="b p l" onclick={() => go("/")}>{t("Zum heutigen Tag", "To today")}</button></Empty></div>
        {/if}
      {/key}
    </Frame>
  {/snippet}
</Start>
