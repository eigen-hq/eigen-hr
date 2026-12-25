-- Somebody from outside gets hurt here too: a driver, a customer. They have no
-- file, so the record holds their name. SQLite cannot take a NOT NULL away, so
-- both tables are made anew, the child first to go so that nothing cascades.
ALTER TABLE accidents RENAME TO accidents_was;
ALTER TABLE accident_away RENAME TO accident_away_was;
DROP INDEX accidents_person;
DROP INDEX accident_away_person;
CREATE TABLE accidents (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT REFERENCES people(id) ON DELETE CASCADE, -- NULL: somebody from outside
  outsider  TEXT NOT NULL DEFAULT '',    -- then their name, or what people called them
  firm      TEXT NOT NULL DEFAULT '',    -- and who they work for; none: a customer or visitor; empty: nobody said
  day       TEXT NOT NULL,
  minute    INTEGER NOT NULL DEFAULT -1, -- from midnight, -1: nobody said
  way       INTEGER NOT NULL DEFAULT 0,  -- on the way to work or home
  place     TEXT NOT NULL DEFAULT '',
  what      TEXT NOT NULL,
  injury    TEXT NOT NULL DEFAULT '',
  aid       TEXT NOT NULL DEFAULT '',    -- who helped, and how
  witness   TEXT NOT NULL DEFAULT '',
  by        TEXT NOT NULL,               -- who wrote it down
  at        TEXT NOT NULL,               -- when the company learned of it
  open_to   TEXT NOT NULL DEFAULT '',    -- the lead who wrote the words, and so may read them
  doctor    TEXT NOT NULL DEFAULT '',    -- who treated it first
  stopped   TEXT NOT NULL DEFAULT '',    -- no, once, later: stopped working because of it; empty: not asked
  traits    TEXT NOT NULL DEFAULT '',    -- home, violence, family, with a space between, or none; empty: not asked
  reported  TEXT NOT NULL DEFAULT '',    -- the day the insurer was told; for somebody from outside: their employer or the liability insurance
  report    TEXT NOT NULL DEFAULT '',    -- JSON: what the report said on that day
  lesson    TEXT NOT NULL DEFAULT '',    -- what helps so that it does not happen again
  learned   TEXT NOT NULL DEFAULT ''     -- none, kept, taught: it stands in the safety briefing; empty: open
);
INSERT INTO accidents (rid, id, person, day, minute, way, place, what, injury, aid, witness, by, at, open_to, doctor, stopped, traits, reported, report, lesson, learned)
  SELECT rid, id, person, day, minute, way, place, what, injury, aid, witness, by, at, open_to, doctor, stopped, traits, reported, report, lesson, learned FROM accidents_was;
CREATE TABLE accident_away (
  rid       INTEGER PRIMARY KEY,
  accident  TEXT NOT NULL REFERENCES accidents(id) ON DELETE CASCADE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  absence   TEXT NOT NULL,
  answer    TEXT NOT NULL DEFAULT '',    -- yes, no; empty: nobody answered yet
  first     TEXT NOT NULL,
  last      TEXT NOT NULL DEFAULT '',
  long      TEXT NOT NULL DEFAULT '',    -- the day it was known to take more than three days
  UNIQUE (accident, absence)
);
INSERT INTO accident_away (rid, accident, person, absence, answer, first, last, long)
  SELECT rid, accident, person, absence, answer, first, last, long FROM accident_away_was;
DROP TABLE accident_away_was;
DROP TABLE accidents_was;
CREATE INDEX accidents_person ON accidents(person, day);
CREATE INDEX accident_away_person ON accident_away(person);
