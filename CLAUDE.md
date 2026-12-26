# Rules for coding agents

`AGENTS.md` is the same file. The README says what this is and how to run it; `make help` lists what
there is to run.

## What it is for

Companies without an HR department. The AI and the rules do the work and recommend like a doctor;
people review and steer. Before a feature, ask: can it do this by itself? Then it does and says so.
What is left to a person comes as one step with its reason, ready to press, and what happens without
it. Never a form to keep up, never a menu of choices without a recommendation.

- **A rule before a model.** Leave, times, dates and money are counted by the program, never by the
  model. A model reads what people wrote and drafts what they send.
- **A quote is really there.** What a model reads out of an application or a list counts only if it
  stands there word for word (`internal/ops/read.go`, `staff.go`).
- **No judging of people.** No grades, no ranking, no automatic no for applicants; no reading of moods
  or of who works how much. That is the law (EU AI Act, GDPR article 22) and the point of the app.
- **Never made up.** What nobody has said is asked once and shown as open, such as the leave somebody
  had taken before the app came (`LeaveYear.Unsure`).
- **Who sees what** is decided in `internal/hr`, not on the page: colleagues see that someone is away
  and not why, a lead sees no pay, an admin of the cell is not HR. A new field needs its answer there
  and a line in `TestWhoSeesWhat`.
- **Whose tool it is.** An operation only some people can ever use stands in `internal/hr/uses.go`, one that
  is needed a few times a year is `Rare`: every assistant reads all its tools with each step.
- **Nothing goes out without a yes.** Operations of kind `op.Reach` and `op.Final` become a card when
  an agent calls them. A page's click is the yes.
- **Everything can be taken back.** Changes run inside `Work`, which logs them and undoes them. What
  cannot be undone says so (`Lasting`).
- **The law comes first** (`internal/law`, `docs/law.md`). A rule names its section in the comment; a
  change needs its source.
- **It forgets.** New data about a person needs a line in `internal/hr/forget.go`.
- **Pictures before lists**, one thing at a time, both tones, a phone at 390 px, keyboard, German and
  English (`t("…", "…")`). A message says what happened, why, and what now (`fault.New`).
- **What the platform has is not built again:** sign-in, people, accounts, computers, models,
  mailboxes, backups. Pay is never worked out here: the month goes to the payroll office.

## How it is built

- A new capability is one `add` in `internal/ops`. The page, the assistant's tool, the own agent's tool
  and the OpenAPI document come from it. After a change: `make gen`.
- `kit/` is a copy and never changed here. A wish for it goes to eigen-crm.
- Money is whole cents, lengths of time are whole minutes, times are UTC, days are `2006-01-02`
  (`civil.Date`).
- What the model must decide goes through `ai.Ask` with a struct; what a rule can decide does not.
- A form takes a sentence and fills itself in (`Said` and `Say` of the kit): what it hears stands in
  `internal/forms`, with its sentences in `TestASentenceFillsAForm`. What can be meant in two ways stays open.
- `e2e/ways.spec.ts` counts the steps of what is done often and holds a maximum; `e2e/steady.spec.ts`
  sees to it that nothing moves while somebody types. A new sheet gets its line in both.
- Other apps use the operations over MCP. Projects belong to whoever bills them: `keepProject` brings
  them in, `listProjectTime` and `markTimeBilled` take the hours out, never someone's start, end or
  breaks.
- Database changes are a new file in `internal/hr/migrations`; one that is out is never edited.

## Before you hand over

`make check`, and `make e2e` when a page changed. Then walk it in `make demo` as the person would, and
as someone else. Commits: Conventional Commits, small. Code, docs and commits are in English.
