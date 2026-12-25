-- Accidents at work and on the way there, a small cut too: the record of each
-- first aid (section 24 (6) DGUV Vorschrift 1), and what the report to the
-- accident insurer needs on top (section 193 SGB VII).
CREATE TABLE accidents (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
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
  reported  TEXT NOT NULL DEFAULT '',    -- the day the insurer was told
  report    TEXT NOT NULL DEFAULT '',    -- JSON: what the report said on that day
  lesson    TEXT NOT NULL DEFAULT '',    -- what helps so that it does not happen again
  learned   TEXT NOT NULL DEFAULT ''     -- none, kept, taught: it stands in the safety briefing; empty: open
);
CREATE INDEX accidents_person ON accidents(person, day);

-- The days somebody was sick after it, and whether that comes from it. The
-- first and last day stand here too: a sick note goes after three years, the
-- record after five.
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
CREATE INDEX accident_away_person ON accident_away(person);
