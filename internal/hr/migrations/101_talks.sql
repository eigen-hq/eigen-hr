-- Talks between two people: who leads somebody, or looks after people, and
-- they. What starts with x_ stays out of the log, for who looks after people
-- reads the log and a talk is between the two. There is no undo for them, so
-- each step has its way back in the app.
CREATE TABLE x_talks (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  lead      TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE, -- who talks with them
  yearly    INTEGER NOT NULL,          -- the one a year; 0: somebody asked for it
  state     TEXT NOT NULL,             -- asked, set, said: one wrote down what was agreed, done;
                                       -- off: called off, it stays a while so that nobody is asked again at once
  day       TEXT NOT NULL DEFAULT '',  -- the day it is to be, then the day it was
  by        TEXT NOT NULL,             -- who did the last step, so the other one is next
  at        TEXT NOT NULL,             -- when
  made      TEXT NOT NULL,             -- when it began
  told      INTEGER NOT NULL DEFAULT 0 -- the round wrote about this step
);
CREATE INDEX x_talks_person ON x_talks(person);
CREATE INDEX x_talks_lead ON x_talks(lead);

-- What one of the two thinks about before. shared: the other may read it.
CREATE TABLE x_thoughts (
  talk      TEXT NOT NULL REFERENCES x_talks(id) ON DELETE CASCADE,
  by        TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  well      TEXT NOT NULL DEFAULT '',
  change    TEXT NOT NULL DEFAULT '',
  next      TEXT NOT NULL DEFAULT '',
  shared    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (talk, by)
);

-- What the two agreed on, in their words. It counts once both said yes.
CREATE TABLE x_agreements (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  talk      TEXT NOT NULL REFERENCES x_talks(id) ON DELETE CASCADE,
  words     TEXT NOT NULL,
  who       TEXT NOT NULL,             -- who does it: person, lead, company
  day       TEXT NOT NULL DEFAULT '',  -- by when, empty: open
  done      TEXT NOT NULL DEFAULT '',  -- the day it was done
  told      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX x_agreements_talk ON x_agreements(talk);
