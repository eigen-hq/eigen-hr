# Eigen HR

HR for companies that have nobody for it. Time off, sick notes, working time by project, contracts,
applicants, coming and going. The app does the paperwork by itself and asks only where a person has
to decide, with one recommendation and its reason.

![Today: what waits for a person, and what is done already](docs/today.webp)

The name is a working title. In the code it is only `hr`.

## What it does

- **The first day without typing.** Give it the list of your payroll office, an Excel table or a
  photo, and every file is there. It asks only for what is missing.
- **Leave settles itself.** Say "a week in March". A wish in nobody's way is agreed on at once and the
  lead is told. One in the way comes with who is away then, and with days close by that work for
  everyone.
- **Closing days in one go.** Say when you shut: it shows what it costs each person and who has too
  little leave, then enters the days for everyone and writes to them.
- **Sick in two presses.** Leave days come back, the doctor's note is asked for on the right day, the
  payroll office knows. Colleagues see that someone is away, never why.
- **Hurt at work.** One sentence and the first-aid record is written. When somebody is away for more
  than three days because of it, the report to the accident insurer is ready before it is due.
- **The big moments.** A child on its way, parental leave, a sick child, a relative who needs care,
  fewer hours: said in one sentence, and the app knows the rights, the deadlines and the letters.
- **Working time without a clock.** It fills in the day the way it usually is; people say yes or
  change it, and book on projects. It counts from their yes, and it says when a day breaks the law.
- **A clock for who has no desk.** Any tablet or old phone on the wall: tap a name, four digits, one
  big button. It works without a network. And the hours account shows the days that made it.
- **The shift plan writes itself.** From how the team worked, leave, rest and agreed hours. When
  someone falls ill it knows who can step in, asks them on a yes, and the first to agree has it.
  Everyone gets their own shifts in the calendar of their phone, and two people can swap theirs.
- **Contracts and letters.** Whoever is hired in a sentence has a contract with the same answer. What
  nobody said is marked in it and filled in beside it. It is agreed on with one press where the law
  allows that, on paper where it does not.
- **Applicants.** A page with your open jobs, and a mailbox such as jobs@ that it reads. It shows what
  an application says to each thing the job needs, word for word. It gives no grades and no ranking
  and turns nobody down: that is yours. A lead who needs somebody says so in a sentence, and the
  finished ad waits for a yes. For the interview it finds times you are there, the applicant
  picks one over a private link, and both calendars and the reminders follow.
- **Coming and going.** From the contract to the account, the first day, the reference and the last
  payroll, each step on time.
- **Ready when someone checks.** Say what the company does, and it knows which proofs, briefings and
  texts belong to it. It reads the days off a photo, asks each person in time, and one press makes the
  list to show.
- **Time to talk.** Once a year it finds a quiet day for a lead and each of their people, with three
  questions to think about and no grades. What they agree on counts when both say yes, and only the
  two of them read it. Paid days for a course, by the law of your state, are asked for with a photo.
- **The law in time.** Who falls below the next minimum wage, whose leave is about to lapse, which
  contract ends: it says so weeks before, and does it on a yes.
- **The month for the payroll office.** Hours, leave and sick days, checked, as a table or as a file
  for DATEV, also before the month is over when the office waits for it: what comes after goes along
  with the next one. It never works out pay itself. The payslips come back through a private link, are checked
  against what was handed over, and one yes gives everyone theirs. Each says what is different from the
  one before.
- **Nobody has to wonder.** What someone asked for stands on their page until there is an answer: with
  whom it lies, since when, and by which day the law wants one.
- **Forgets, and says so.** Applications, times and files go when the law says so
  ([docs/law.md](docs/law.md)). Who asks to be deleted hears what is gone, what stays, by which law
  and until when. And everyone sees on which days their file was opened.

What a person can do on a page, their own assistant can do over MCP, and an app over HTTP
(`POST /api/<operation>`, described at `/api/openapi.json`): there is one list of operations behind all
three. Everyone sees what is theirs; who leads a team sees no pay; an admin of the server is not HR.
What leaves the house, gives rights or is gone for good an AI only prepares: the step is tried first,
so what stands in the way comes up at once, and then a person says yes to one sentence.

Its own assistant looks into the calendar of Eigen Office, where that runs beside it, when you enter
a day: only yours, as you, and nothing counts before you said so.

It knows German employment law and speaks German and English.

## Try it

```
docker run --rm -p 8080:8080 ghcr.io/eigen-hq/eigen-hr demo
```

Then open http://localhost:8080: a made-up bakery with fourteen people and a year behind it. The
picture at the top right changes who you are. Nothing is sent. `demo -empty` starts with the people
and nothing else, as on the first day. With a model of your own it also talks, reads and drafts:

```
docker run --rm -p 8080:8080 -e MODEL_URL=https://…/v1 -e MODEL_KEY=… -e MODEL_DEFAULT=… \
  ghcr.io/eigen-hq/eigen-hr demo
```

Without a model everything runs that a rule can do, which is most of it.

## Run it

It is made for a cell of [eigen-platform](https://github.com/eigen-hq/eigen-platform), which brings
sign-in, people, accounts and computers, the model, mailboxes, backups and updates;
[`cell.yaml`](cell.yaml) says how. Nothing of that is built in here a second time. Anywhere else it
needs an OpenID Connect provider; the variables are the ones in `cell.yaml`.

One program with the page inside, about 45 MB of memory at rest, one SQLite file and the papers in
`/data`.

## Work on it

```
make setup     # once
make demo      # http://localhost:8080, the made-up bakery
make dev       # the same, the page rebuilt as you type: http://localhost:5230
make check     # everything but the browser, half a minute
make e2e       # the ways people take, and every page in both tones, in a browser
```

| Folder | What is in it |
|---|---|
| `internal/law` | Employment law as rules: leave, working time, sickness, notice, how long to keep what |
| `internal/hr` | People, time off, times, papers, applicants, and what waits for whom |
| `internal/ops` | The operations, the agent, mail, the public pages for applicants, the example |
| `internal/roster`, `dayplan`, `payroll`, `civil` | Reading a list of staff; what a day probably was; the files for the payroll; days without a clock |
| `internal/forms` | What the forms read out of one sentence, by rules: from when, how many hours, how much |
| `internal/pdf`, `letter` | Reading, splitting and drawing the PDFs of the payroll office, in a process of its own; letters as PDFs |
| `web` | Its pages, in Svelte 5 with the building blocks of [eigen-ui](https://github.com/eigen-hq/eigen-ui) |
| `kit` | What every app of this kind needs, a copy from [eigen-crm](https://github.com/eigen-hq/eigen-crm); never changed here |

To release, raise `version` in `package.json` and `cell.yaml` and merge to `main`: the workflow puts
out the image for amd64 and arm64.

## License

[AGPL-3.0](LICENSE). The licenses of everything inside the image are in its `/notices`.
