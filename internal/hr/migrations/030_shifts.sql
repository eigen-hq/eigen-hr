-- Shifts. A week nobody published is worked out each time it is looked at,
-- from what the team needs; only what a person decided about it is kept here.
-- Once it is out, all its shifts are.

-- A kind of shift and how many people it takes.
CREATE TABLE needs (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  team      TEXT NOT NULL,
  begins    INTEGER NOT NULL,            -- minutes from midnight
  ends      INTEGER NOT NULL,            -- past midnight: more than 1440
  brk       INTEGER NOT NULL DEFAULT 0,
  skill     TEXT NOT NULL DEFAULT '',    -- a job title, where it takes one
  week      TEXT NOT NULL,               -- people per weekday from Sunday, a JSON list of seven
  days      TEXT NOT NULL DEFAULT '{}'   -- other numbers on single days, JSON
);
CREATE INDEX needs_team ON needs(team);

-- Times of the week someone cannot work, as they said once.
CREATE TABLE cannot (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL UNIQUE REFERENCES people(id) ON DELETE CASCADE,
  times     TEXT NOT NULL                -- a JSON list of {weekday, from, to}
);

CREATE TABLE shifts (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  team      TEXT NOT NULL,
  day       TEXT NOT NULL,
  begins    INTEGER NOT NULL,
  ends      INTEGER NOT NULL,
  brk       INTEGER NOT NULL DEFAULT 0,
  skill     TEXT NOT NULL DEFAULT '',
  person    TEXT NOT NULL DEFAULT '',    -- empty: open
  was       TEXT NOT NULL DEFAULT '[]',  -- whose it was before they were away, a JSON list of ids
  hand      INTEGER NOT NULL DEFAULT 0,  -- a person decided this
  extra     INTEGER NOT NULL DEFAULT 0,  -- beside the need, for someone's hours
  gone      INTEGER NOT NULL DEFAULT 0,  -- no such extra shift, please
  why       TEXT NOT NULL DEFAULT '',
  offered   INTEGER NOT NULL DEFAULT 0,  -- who has it would like to give it away
  wish      TEXT NOT NULL DEFAULT '',    -- who would take it, where the lead decides
  asked     TEXT NOT NULL DEFAULT ''     -- when people were asked to step in
);
CREATE INDEX shifts_team ON shifts(team, day);
CREATE INDEX shifts_person ON shifts(person, day);

-- A week that is out.
CREATE TABLE plans (
  rid       INTEGER PRIMARY KEY,
  team      TEXT NOT NULL,
  monday    TEXT NOT NULL,
  since     TEXT NOT NULL,               -- the plan holds from this day of the week
  at        TEXT NOT NULL,               -- when people were told last
  UNIQUE (team, monday)
);

-- What someone was told of a week, and the hours due for it.
CREATE TABLE planned (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  monday    TEXT NOT NULL,
  since     TEXT NOT NULL,
  due       INTEGER NOT NULL,            -- minutes, see shiftplan.Spread
  said      TEXT NOT NULL,               -- the shifts they were told of, JSON
  UNIQUE (person, monday)
);

-- Who was asked to step in. x_ keeps it out of the log: a no is nobody's
-- business the day after, and then it is deleted.
CREATE TABLE x_asks (
  shift     TEXT NOT NULL,
  person    TEXT NOT NULL,
  at        TEXT NOT NULL,
  no        INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (shift, person)
);
