<script lang="ts">
  import { at, call, cards, data, lazy, pages, t, talk, things, type Area, type Hit, type Me, type Proposal } from "@cell/app";
  import Frame from "@cell/app/Frame.svelte";
  import Pages from "@cell/app/Pages.svelte";
  import Start from "@cell/app/Start.svelte";
  import { api } from "./api.ts";
  import Plain from "./parts/Plain.svelte";
  import Shown from "./parts/Shown.svelte";
  import MailCard from "./parts/MailCard.svelte";
  import MeetMail from "./parts/MeetMail.svelte";
  import Today from "./pages/Today.svelte";

  const Person = lazy(() => import("./pages/Person.svelte")), Settings = lazy(() => import("./pages/Settings.svelte"));
  // What stands behind the first word of an address the page reads itself (part in words.ts).
  pages({
    "/": Today,
    "/time": lazy(() => import("./pages/Time.svelte")),
    "/plan": lazy(() => import("./pages/Plan.svelte")),
    "/leave": lazy(() => import("./pages/Leave.svelte")),
    "/team": lazy(() => import("./pages/Team.svelte")),
    "/people": lazy(() => import("./pages/People.svelte")),
    "/people/*": Person,
    "/me*": Person,
    "/proofs": lazy(() => import("./pages/Proofs.svelte")),
    "/read*": lazy(() => import("./pages/Read.svelte")),
    "/oneonone/*": lazy(() => import("./pages/OneOnOne.svelte")),
    "/papers/*": lazy(() => import("./pages/Paper.svelte")),
    "/payslips/*": lazy(() => import("./pages/Payslip.svelte")),
    "/confirmations/*": lazy(() => import("./pages/Confirmation.svelte")),
    "/accidents": lazy(() => import("./pages/Accidents.svelte")),
    "/accidents/*": lazy(() => import("./pages/Accident.svelte")),
    "/jobs": lazy(() => import("./pages/Jobs.svelte")),
    "/jobs/*": lazy(() => import("./pages/Job.svelte")),
    "/applicants/*": lazy(() => import("./pages/Applicant.svelte")),
    "/payroll/raise": lazy(() => import("./pages/Raise.svelte")),
    "/payroll*": lazy(() => import("./pages/Payroll.svelte")),
    "/settings*": Settings,
  });

  things((ref) => {
    const [kind, id] = ref.split("/");
    return { wait: `/?wait=${id}`, person: `/people/${id}`, paper: `/papers/${id}`, job: `/jobs/${id}`, applicant: `/applicants/${id}`, month: `/payroll/${id}`, payslip: `/payslips/${id}`, confirmation: `/confirmations/${id}`, briefing: `/read/${id}`, accident: `/accidents/${id}`, project: "/time", leave: "/leave", plan: `/plan?week=${id}`, team: "/team", calendar: "/settings#calendar" }[kind ?? ""];
  });
  const plain = { card: Plain };
  cards({
    askLeave: { ...plain, yes: { de: "Ja, eintragen", en: "Yes, enter it" } },
    decideLeave: plain,
    saySick: { ...plain, yes: { de: "Krank melden", en: "Say I am ill" } },
    ...Object.fromEntries(["tellChild", "childBorn", "childLost", "takeParentalLeave", "moveReturn", "sickChild", "careForRelative", "askHours", "decideWish"].map((op) => [op, plain])),
    hirePerson: { ...plain, yes: { de: "Einstellen", en: "Hire" } },
    hireApplicant: { ...plain, yes: { de: "Einstellen", en: "Hire" } },
    changePerson: plain,
    payTo: { ...plain, yes: { de: "Ja, auf dieses Konto", en: "Yes, to this account" }, did: { de: "Gilt ab jetzt.", en: "Holds from now on." } },
    takeMonthBack: { ...plain, yes: { de: "Wieder öffnen", en: "Open it again" } },
    setTerms: plain,
    endJob: { ...plain, yes: { de: "Austritt eintragen", en: "Enter that they leave" } },
    tellDay: plain,
    keepPaper: plain,
    keepJob: plain,
    keepRules: plain,
    moveApplicant: plain,
    keepExtra: plain,
    sendPaper: { card: Shown, yes: { de: "Schicken", en: "Send" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    openJob: { card: Shown, yes: { de: "Veröffentlichen", en: "Publish" }, did: { de: "Die Stelle ist online.", en: "The job is online." } },
    mailApplicant: { card: MailCard, yes: { de: "Senden", en: "Send" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    offerInterview: { card: MeetMail, yes: { de: "Senden", en: "Send" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    remindInterview: { ...plain, yes: { de: "Erinnern", en: "Remind them" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    cancelInterview: { ...plain, yes: { de: "Absagen", en: "Call it off" }, did: { de: "Abgesagt.", en: "Called off." } },
    nameHR: { ...plain, yes: { de: "Ja, sie dürfen das", en: "Yes, they may" }, did: { de: "Gilt ab jetzt.", en: "Holds from now on." } },
    takeParentalLeave: { ...plain, yes: { de: "Ja, so melde ich sie an", en: "Yes, that is what I ask for" }, did: { de: "Angemeldet. Die Bescheinigung liegt bei der Personalabteilung.", en: "Asked for. The certificate is with who looks after people." } },
    tellPayrollOfChild: { ...plain, yes: { de: "Melden", en: "Tell them" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    keepStandIn: { ...plain, yes: { de: "Ja, so machen wir es", en: "Yes, let us do that" }, did: { de: "Gilt ab jetzt.", en: "Holds from now on." } },
    keepClosing: { ...plain, yes: { de: "Eintragen und allen schreiben", en: "Enter it and write to all" }, did: { de: "Eingetragen, alle bekommen eine Mail.", en: "Entered, everyone gets a mail." } },
    cancelClosing: { ...plain, yes: { de: "Zurücknehmen und allen schreiben", en: "Take it back and write to all" }, did: { de: "Zurückgenommen, alle bekommen eine Mail.", en: "Taken back, everyone gets a mail." } },
    answerClosing: { ...plain, yes: { de: "Ja, das ist meine Antwort", en: "Yes, that is my answer" } },
    namePayroll: { ...plain, yes: { de: "Ja, dorthin", en: "Yes, there" }, did: { de: "Gilt ab jetzt.", en: "Holds from now on." } },
    openAccount: { ...plain, yes: { de: "Anlegen und einladen", en: "Create and invite" } },
    closeAccount: { ...plain, yes: { de: "Schließen", en: "Close it" } },
    handOverMonth: { ...plain, yes: { de: "Übergeben", en: "Hand over" }, did: { de: "Der Monat ist beim Lohn.", en: "The month is with the payroll." } },
    publishPlan: { ...plain, yes: { de: "Dem Team schicken", en: "Send to the team" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    askForCover: { ...plain, yes: { de: "Fragen", en: "Ask them" }, did: { de: "Gefragt.", en: "Asked." } },
    handOutPayslips: { ...plain, yes: { de: "Austeilen", en: "Hand out" }, did: { de: "Verteilt.", en: "Handed out." } },
    askForConfirmation: { ...plain, yes: { de: "Ja, anfragen", en: "Yes, ask for it" } },
    handOutConfirmation: { card: Shown, yes: { de: "Bestätigen und aushändigen", en: "Confirm and hand out" }, did: { de: "Ausgehändigt.", en: "Handed out." } },
    answerQuestion: { ...plain, yes: { de: "Antworten", en: "Answer" }, did: { de: "Gesagt. Die Antwort ist unterwegs.", en: "Said. The answer is on its way." } },
    raisePay: { ...plain, yes: { de: "Anheben", en: "Raise it" }, did: { de: "Angehoben. Die Briefe liegen bereit.", en: "Raised. The letters are ready." } },
    handOutRaises: { ...plain, yes: { de: "Austeilen", en: "Hand out" }, did: { de: "Verteilt.", en: "Handed out." } },
    askPayrollOffice: { ...plain, yes: { de: "Fragen", en: "Ask" }, did: { de: "Ist unterwegs.", en: "On its way." } },
    giveBriefing: { card: Shown, yes: { de: "Zum Lesen geben", en: "Give it to them" }, did: { de: "Liegt bei allen bereit.", en: "It is there for them." } },
    keepTrade: { card: Shown, yes: { de: "Ja, kümmere dich darum", en: "Yes, look after it" }, did: { de: "Eingerichtet. Wer etwas braucht, bekommt Bescheid.", en: "Set up. Whoever needs something is told." } },
    remindAbout: { ...plain, yes: { de: "Erinnern", en: "Remind them" }, did: { de: "Die Mails sind unterwegs.", en: "The mails are on their way." } },
    confirmBriefing: { card: Shown, yes: { de: "Gelesen und verstanden", en: "Read and understood" }, did: { de: "Danke.", en: "Thank you." } },
    forgetPerson: { ...plain, yes: { de: "Für immer löschen", en: "Delete for good" }, did: { de: "Gelöscht.", en: "Deleted." } },
    forgetPaper: { ...plain, yes: { de: "Für immer löschen", en: "Delete for good" }, did: { de: "Gelöscht.", en: "Deleted." } },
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
    talk.ref = !b || b === "me" ? "" : a === "people" ? `person/${b}` : a === "papers" ? `paper/${b}` : a === "jobs" ? `job/${b}` : a === "applicants" ? `applicant/${b}` : a === "accidents" ? `accident/${b}` : a === "payroll" && b !== "raise" ? `month/${b}` : "";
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
    const home: Record<string, string> = { "/": "/", "/time": "/time", "/plan": "/time", "/leave": "/leave", "/team": "/leave", "/people": "/people", "/me": "/people", "/proofs": "/people", "/read": "/people", "/papers": "/people", "/payslips": "/people", "/confirmations": "/people", "/accidents": "/people", "/oneonone": "/people", "/jobs": "/jobs", "/applicants": "/jobs", "/payroll": "/payroll" };
    return home[p] === a.href;
  };
  const tabs = $derived((me: Me) =>
    parts[0] === "leave" || parts[0] === "team"
      ? [{ href: "/leave", label: t("Mein Urlaub", "My time off") }, { href: "/team", label: t("Wer ist da", "Who is here") }]
      : (parts[0] === "people" && !parts[1]) || parts[0] === "me" || parts[0] === "proofs"
        ? [{ href: "/people", label: t("Alle", "Everyone") }, ...(me.more.proofs || parts[0] === "proofs" ? [{ href: "/proofs", label: t("Nachweise", "Proofs") }] : []), { href: "/me", label: t("Meine Akte", "My file") }]
        : parts[0] === "time" || parts[0] === "plan"
          ? me.more.plan ? [{ href: "/time", label: t("Meine Zeit", "My time") }, { href: "/plan", label: t("Plan", "Plan") }] : []
          : [],
  );
  const ideas = (me: Me) =>
    me.more.hr
      ? [t("Wer hat nächste Woche Urlaub?", "Who is off next week?"), t("Nele fängt am 4. Januar an, ist alles bereit?", "Nele starts on 4 January, is everything ready?"), t("Schreib eine Stelle für den Laden aus", "Write a job ad for the shop"), t("Was fehlt noch für den Lohn?", "What is still missing for the payroll?")]
      : [t("Ich bin krank", "I am ill"), t("Ich möchte Anfang Februar eine Woche frei", "I would like a week off in early February"), t("Gestern war ich bis 17 Uhr da", "Yesterday I was here until 5 pm"), t("Wie viel Urlaub habe ich noch?", "How much leave do I have left?"), t("Ich brauche eine Bescheinigung für meinen Vermieter", "I need a confirmation for my landlord")];

  const today = data(() => api.getToday({}), ["people", "absences", "days", "papers", "steps", "applicants", "meets", "jobs", "months", "payslips", "confirmations", "questions", "settings", "terms", "proposal", "notes", "corrections", "extras", "later", "shifts", "plans", "needs", "proofs", "briefings", "briefing_texts", "confirms", "things", "homes", "accidents", "accident_away", "courses", "talks"]);
  const made = data(async () => (await call<{ proposals: Proposal[] }>("listProposals", { state: "open" })).proposals.filter((p) => !p.talk), ["proposal"]);
  // An answer that is drafted already stands as its own card, not twice.
  const waits = $derived((today.value?.waits ?? []).filter((w) => !made.value?.some((p) => p.ref === "applicant/" + w.id.replace(/^wrote-/, ""))));
</script>

<Start>
  {#snippet children(me)}
    <Frame title="HR" {me} areas={areas(me, waits.length + (made.value?.length ?? 0))} tabs={tabs(me)} {on} {find} ideas={ideas(me)}>
      {#key parts.slice(0, 2).join("/")}<Pages {me} {today} {made} {waits} />{/key}
    </Frame>
  {/snippet}
</Start>
