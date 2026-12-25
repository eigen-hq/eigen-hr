-- Closing days: the company shuts, and everyone it concerns has the days off.
CREATE TABLE closings (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  name      TEXT NOT NULL DEFAULT '',  -- what people call it, empty: closing days
  first     TEXT NOT NULL,
  last      TEXT NOT NULL,
  teams     TEXT NOT NULL DEFAULT '[]', -- whom it concerns, a JSON list of teams; none: everyone
  fill      TEXT NOT NULL DEFAULT '{}', -- what covers the days somebody lacks, by person: comp, unpaid, paid
  said      TEXT NOT NULL,
  said_by   TEXT NOT NULL
);
ALTER TABLE absences ADD COLUMN closing TEXT NOT NULL DEFAULT '';  -- the closing days it stands for
ALTER TABLE absences ADD COLUMN part TEXT NOT NULL DEFAULT '';     -- the half that is off: morning, afternoon; empty: nobody said
ALTER TABLE absences ADD COLUMN occasion TEXT NOT NULL DEFAULT ''; -- what a special leave is for, see the settings
CREATE INDEX absences_closing ON absences(closing) WHERE closing <> '';

-- Why a term is fixed (section 14 (1) TzBfG), such as standing in for somebody.
ALTER TABLE terms ADD COLUMN reason TEXT NOT NULL DEFAULT '';

-- Since when somebody has a severe disability, for the extra leave. Their own
-- business: only they and who looks after people read it.
CREATE TABLE severe (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL UNIQUE REFERENCES people(id) ON DELETE CASCADE,
  since     TEXT NOT NULL,
  until     TEXT NOT NULL DEFAULT ''
);

-- Who answers in place of a lead while they are away.
CREATE TABLE standins (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL UNIQUE REFERENCES people(id) ON DELETE CASCADE,
  standin   TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE
);
