-- Eigen HR. Days are text (2026-12-24), times are UTC (RFC 3339), money is
-- whole cents, lengths of time are whole minutes, leave is counted in days.
-- rid is the row's number for the log and its undo; id is what the app says.

CREATE TABLE people (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  sub       TEXT NOT NULL DEFAULT '',  -- the account's id in the identity, empty before there is one
  username  TEXT NOT NULL DEFAULT '',
  name      TEXT NOT NULL,
  mail      TEXT NOT NULL DEFAULT '',  -- the address at work
  own_mail  TEXT NOT NULL DEFAULT '',  -- the private one, for before the first and after the last day
  phone     TEXT NOT NULL DEFAULT '',
  born      TEXT NOT NULL DEFAULT '',
  street    TEXT NOT NULL DEFAULT '',
  town      TEXT NOT NULL DEFAULT '',
  title     TEXT NOT NULL DEFAULT '',  -- what they do
  team      TEXT NOT NULL DEFAULT '',
  lead      TEXT NOT NULL DEFAULT '',  -- who decides about their leave: a person's id
  region    TEXT NOT NULL DEFAULT '',  -- the state they work in, empty: the company's
  start     TEXT NOT NULL DEFAULT '',
  end       TEXT NOT NULL DEFAULT '',
  number    TEXT NOT NULL DEFAULT '',  -- personnel number in the payroll
  time_from TEXT NOT NULL DEFAULT '',  -- from when their time is recorded here
  time_before INTEGER NOT NULL DEFAULT 0, -- minutes on their time account from before that
  carried   REAL NOT NULL DEFAULT 0,   -- leave they brought along in that year, below zero: taken before they were in here
  carried_year INTEGER NOT NULL DEFAULT 0, -- 0: nobody has said
  active    INTEGER NOT NULL DEFAULT 1, -- the account is open
  changed   TEXT NOT NULL
);
CREATE UNIQUE INDEX people_sub ON people(sub) WHERE sub <> '';

-- What only the payroll needs. Apart, so nothing else reads it by accident.
CREATE TABLE payfacts (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL UNIQUE REFERENCES people(id) ON DELETE CASCADE,
  iban      TEXT NOT NULL DEFAULT '',
  tax_id    TEXT NOT NULL DEFAULT '',
  social_no TEXT NOT NULL DEFAULT '',
  insurer   TEXT NOT NULL DEFAULT '',
  private_insured INTEGER NOT NULL DEFAULT 0,
  changed   TEXT NOT NULL
);

-- What holds from a day on. A raise or new hours are a new row.
CREATE TABLE terms (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  since     TEXT NOT NULL,
  kind      TEXT NOT NULL,             -- open, fixed, mini, student, trainee, intern
  until     TEXT NOT NULL DEFAULT '',
  trial_to  TEXT NOT NULL DEFAULT '',
  week      TEXT NOT NULL,             -- minutes per weekday from Sunday, a JSON list of seven
  leave     REAL NOT NULL,
  pay       INTEGER NOT NULL DEFAULT 0,
  pay_per   TEXT NOT NULL DEFAULT 'month', -- month, hour
  notice    INTEGER NOT NULL DEFAULT 0,
  notice_same INTEGER NOT NULL DEFAULT 1,
  why       TEXT NOT NULL DEFAULT '',
  UNIQUE (person, since)
);

CREATE TABLE absences (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL,             -- leave, sick, child, special, unpaid, comp, parental, maternity, training
  first     TEXT NOT NULL,
  last      TEXT NOT NULL,             -- empty: open, only for sick
  half      INTEGER NOT NULL DEFAULT 0,
  state     TEXT NOT NULL,             -- asked, yes, no, off
  note      TEXT NOT NULL DEFAULT '',  -- for who decides
  asked     TEXT NOT NULL,
  why_wait  TEXT NOT NULL DEFAULT '',  -- what the rule stumbled over, a JSON list
  decided   TEXT NOT NULL DEFAULT '',
  decided_by TEXT NOT NULL DEFAULT '', -- a person's id, or rule
  answer    TEXT NOT NULL DEFAULT '',
  doctor_to TEXT NOT NULL DEFAULT '',  -- a doctor's word covers it to this day
  cut_by    TEXT NOT NULL DEFAULT ''   -- a sickness that gave days of this leave back
);
CREATE INDEX absences_person ON absences(person, first);
CREATE INDEX absences_days ON absences(first, last);

CREATE TABLE days (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  day       TEXT NOT NULL,
  work      TEXT NOT NULL,             -- a JSON list of {from, to} in minutes
  brk       INTEGER NOT NULL DEFAULT 0,
  note      TEXT NOT NULL DEFAULT '',
  running   INTEGER NOT NULL DEFAULT 0, -- the last stretch has not ended yet
  confirmed TEXT NOT NULL DEFAULT '',
  confirmed_by TEXT NOT NULL DEFAULT '',
  changed   TEXT NOT NULL,
  UNIQUE (person, day)
);

CREATE TABLE projects (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  source    TEXT NOT NULL DEFAULT '',  -- the app that keeps it, empty: here
  external  TEXT NOT NULL DEFAULT '',
  number    TEXT NOT NULL DEFAULT '',
  name      TEXT NOT NULL,
  customer  TEXT NOT NULL DEFAULT '',
  billable  INTEGER NOT NULL DEFAULT 1,
  open      INTEGER NOT NULL DEFAULT 1,
  activities TEXT NOT NULL DEFAULT '[]',
  managers  TEXT NOT NULL DEFAULT '[]', -- usernames who may read what is booked
  url       TEXT NOT NULL DEFAULT '',
  changed   TEXT NOT NULL
);
CREATE UNIQUE INDEX projects_external ON projects(source, external) WHERE source <> '';

CREATE TABLE bookings (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  day       TEXT NOT NULL,
  project   TEXT NOT NULL REFERENCES projects(id),
  activity  TEXT NOT NULL DEFAULT '',
  minutes   INTEGER NOT NULL,
  note      TEXT NOT NULL DEFAULT '',
  invoice   TEXT NOT NULL DEFAULT '',
  invoice_url TEXT NOT NULL DEFAULT '',
  changed   TEXT NOT NULL
);
CREATE INDEX bookings_project ON bookings(project, day);
CREATE INDEX bookings_person ON bookings(person, day);

-- The yearly word about leave that lapses. Without it nothing lapses.
CREATE TABLE told (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  year      INTEGER NOT NULL,
  at        TEXT NOT NULL,
  days      REAL NOT NULL,
  words     TEXT NOT NULL,
  UNIQUE (person, year)
);

CREATE TABLE papers (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL,             -- contract, change, certificate, reference, notice, letter, other
  title     TEXT NOT NULL,
  words     TEXT NOT NULL DEFAULT '',  -- Markdown, for one written here
  file      TEXT NOT NULL DEFAULT '',  -- a file's id, for one brought in
  state     TEXT NOT NULL,             -- draft, sent, agreed
  terms     TEXT NOT NULL DEFAULT '',
  on_paper  INTEGER NOT NULL DEFAULT 0, -- needs signatures by hand
  made      TEXT NOT NULL,
  sent      TEXT NOT NULL DEFAULT '',
  agreed    TEXT NOT NULL DEFAULT '',
  seen      INTEGER NOT NULL DEFAULT 1  -- the person may read it
);
CREATE INDEX papers_person ON papers(person);

CREATE TABLE jobs (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  slug      TEXT NOT NULL UNIQUE,
  title     TEXT NOT NULL,
  words     TEXT NOT NULL DEFAULT '',  -- the ad, Markdown
  needs     TEXT NOT NULL DEFAULT '[]', -- what the job asks for, a JSON list of sentences
  place     TEXT NOT NULL DEFAULT '',
  hours     TEXT NOT NULL DEFAULT '',
  pay       TEXT NOT NULL DEFAULT '',
  team      TEXT NOT NULL DEFAULT '',
  lead      TEXT NOT NULL DEFAULT '',
  state     TEXT NOT NULL,             -- draft, open, closed; standing: for who names no job
  opened    TEXT NOT NULL DEFAULT '',
  changed   TEXT NOT NULL
);

CREATE TABLE applicants (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  job       TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  name      TEXT NOT NULL,
  mail      TEXT NOT NULL DEFAULT '',
  phone     TEXT NOT NULL DEFAULT '',
  words     TEXT NOT NULL DEFAULT '',  -- what they wrote
  files     TEXT NOT NULL DEFAULT '[]',
  read      TEXT NOT NULL DEFAULT '',  -- what the application says to each need, JSON; never a grade
  stage     TEXT NOT NULL,             -- new, talk, offer, hired, no
  came      TEXT NOT NULL,
  moved     TEXT NOT NULL,
  moved_by  TEXT NOT NULL DEFAULT '',
  talk_at   TEXT NOT NULL DEFAULT '',
  keep      INTEGER NOT NULL DEFAULT 0, -- they agreed to be kept for later jobs
  gone_on   TEXT NOT NULL DEFAULT '',  -- deleted on this day
  source    TEXT NOT NULL DEFAULT '',  -- page, mail, or who brought it in
  address   TEXT NOT NULL DEFAULT '',  -- the mailbox of ours they wrote to
  letter    TEXT NOT NULL DEFAULT '',  -- the Message-ID of their last mail, so an answer joins it
  wrote     TEXT NOT NULL DEFAULT '',  -- when they answered, until someone here saw to it
  person    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX applicants_job ON applicants(job, stage);

CREATE TABLE remarks (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  applicant TEXT NOT NULL REFERENCES applicants(id) ON DELETE CASCADE,
  by        TEXT NOT NULL,             -- a person's id, applicant, or agent
  at        TEXT NOT NULL,
  mail      INTEGER NOT NULL DEFAULT 0, -- sent to or by the applicant
  words     TEXT NOT NULL
);

-- The shared mailboxes applications come to, and how far each is read. What
-- starts with x_ stays out of the log: it can be read again.
CREATE TABLE x_mailboxes (
  address   TEXT PRIMARY KEY,
  valid     INTEGER NOT NULL DEFAULT 0,
  next      INTEGER NOT NULL DEFAULT 0,
  read_at   TEXT NOT NULL DEFAULT '',
  fault     TEXT NOT NULL DEFAULT ''   -- why it cannot be read, in both languages
);

CREATE TABLE x_post (
  id        TEXT PRIMARY KEY,          -- Message-ID
  applicant TEXT REFERENCES applicants(id) ON DELETE CASCADE,
  address   TEXT NOT NULL,
  valid     INTEGER NOT NULL DEFAULT 0,
  uid       INTEGER NOT NULL DEFAULT 0,
  kind      TEXT NOT NULL,             -- application, answer, sent, other
  name      TEXT NOT NULL DEFAULT '',
  mail      TEXT NOT NULL DEFAULT '',
  subject   TEXT NOT NULL DEFAULT '',
  at        TEXT NOT NULL
);

-- Lists of people somebody handed in. They hold everyone's pay, so they go
-- once they are read in, or the day after.
CREATE TABLE x_lists (
  file      INTEGER PRIMARY KEY,
  at        TEXT NOT NULL
);

-- What happens when someone comes or goes.
CREATE TABLE steps (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  plan      TEXT NOT NULL,             -- in, out
  key       TEXT NOT NULL DEFAULT '',  -- a step the app knows, empty: one a person added
  title     TEXT NOT NULL,
  who       TEXT NOT NULL,             -- app, people, lead, person, it
  due       TEXT NOT NULL DEFAULT '',
  done      TEXT NOT NULL DEFAULT '',
  done_by   TEXT NOT NULL DEFAULT '',
  said      TEXT NOT NULL DEFAULT '',  -- how it went
  pos       INTEGER NOT NULL
);
CREATE INDEX steps_person ON steps(person, plan, pos);

CREATE TABLE months (
  rid       INTEGER PRIMARY KEY,
  month     TEXT NOT NULL UNIQUE,          -- the first of the month
  sent      TEXT NOT NULL,
  sent_by   TEXT NOT NULL,
  sent_to   TEXT NOT NULL DEFAULT '',
  rows      TEXT NOT NULL              -- what was handed over, as it was then
);

CREATE TABLE extras (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  month     TEXT NOT NULL,
  title     TEXT NOT NULL,
  cents     INTEGER NOT NULL DEFAULT 0,
  minutes   INTEGER NOT NULL DEFAULT 0, -- overtime paid out
  by        TEXT NOT NULL
);

-- What the app told someone or did by rule, each once. The key says what.
CREATE TABLE notes (
  rid       INTEGER PRIMARY KEY,
  key       TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL DEFAULT '',  -- who it is for, empty: who looks after people
  about     TEXT NOT NULL DEFAULT '',  -- whom it is about
  kind      TEXT NOT NULL,
  at        TEXT NOT NULL,
  words     TEXT NOT NULL DEFAULT '{}' -- what the kind's sentence needs, JSON
);
CREATE INDEX notes_at ON notes(at);

CREATE TABLE freedays (
  rid       INTEGER PRIMARY KEY,
  day       TEXT NOT NULL UNIQUE,
  name      TEXT NOT NULL,
  share     REAL NOT NULL DEFAULT 1    -- 1 the whole day, 0.5 half of it
);

CREATE TABLE settings (
  rid       INTEGER PRIMARY KEY,
  key       TEXT NOT NULL UNIQUE,
  value     TEXT NOT NULL
);
