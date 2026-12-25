-- A child on its way or just here. Only the person and who looks after people
-- know of it; who leads them once lead_knows is 1. Why a birth has twelve
-- weeks after it is not kept, and nothing about how a pregnancy went.
CREATE TABLE children (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  role      TEXT NOT NULL,             -- mother: the protection is hers; parent: the father or the other parent
  due       TEXT NOT NULL DEFAULT '',  -- the expected birthday
  born      TEXT NOT NULL DEFAULT '',
  longer    INTEGER NOT NULL DEFAULT 0, -- twelve weeks after the birth instead of eight
  works_to  TEXT NOT NULL DEFAULT '',  -- she wants to work on to this day, although the six weeks have begun
  lead_knows INTEGER NOT NULL DEFAULT 0,
  lost      TEXT NOT NULL DEFAULT '',  -- it ended on this day; then only this and the next one stay, and not for long
  safe_to   TEXT NOT NULL DEFAULT '',  -- no notice until then, set after a loss
  told      TEXT NOT NULL
);
CREATE INDEX children_person ON children(person);

-- Wishes a person answers, each with the right behind it and its last day.
CREATE TABLE wishes (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL,             -- hours, parental, return, care
  since     TEXT NOT NULL,
  until     TEXT NOT NULL DEFAULT '',  -- empty: for good
  week      TEXT NOT NULL DEFAULT '',  -- minutes per weekday from Sunday, a JSON list of seven
  rule      TEXT NOT NULL DEFAULT '',  -- the right, such as tzbfg-8
  holds     TEXT NOT NULL,             -- the day the right gives, at or after since
  answer_by TEXT NOT NULL,
  silence   INTEGER NOT NULL DEFAULT 0, -- no answer by then counts as yes
  state     TEXT NOT NULL,             -- asked, yes, no, off
  note      TEXT NOT NULL DEFAULT '',
  asked     TEXT NOT NULL,
  decided   TEXT NOT NULL DEFAULT '',
  decided_by TEXT NOT NULL DEFAULT '', -- a person's id, or rule
  answer    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX wishes_person ON wishes(person);
CREATE INDEX wishes_open ON wishes(state, answer_by);
