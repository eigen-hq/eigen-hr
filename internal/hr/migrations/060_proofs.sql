-- What people have to show: a certificate, a permit, a licence somebody looked
-- at. The newest of a kind holds; the ones before it stay as its history.
CREATE TABLE proofs (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL,             -- a kind in package law, such as hygiene or right
  title     TEXT NOT NULL DEFAULT '',  -- what a training or the company's own kind is called
  issued    TEXT NOT NULL DEFAULT '',  -- the day on it
  until     TEXT NOT NULL DEFAULT '',  -- the last day it holds, empty: for good
  file      TEXT NOT NULL DEFAULT '',
  state     TEXT NOT NULL,             -- kept, none: they need none, lost: they have none to show
  by        TEXT NOT NULL DEFAULT '',  -- who entered it
  at        TEXT NOT NULL,
  over      INTEGER NOT NULL DEFAULT 0 -- a newer one took its place
);
CREATE INDEX proofs_person ON proofs(person, over);

-- Something to read and confirm, or a briefing somebody holds in person.
CREATE TABLE briefings (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  key       TEXT NOT NULL DEFAULT '',  -- the draft it came from: safety, hygiene, privacy and so on
  title     TEXT NOT NULL,
  held      INTEGER NOT NULL DEFAULT 0, -- told in person, not only read
  every     INTEGER NOT NULL DEFAULT 0, -- again after so many months, 0: once
  aim       TEXT NOT NULL DEFAULT '{}', -- who it is for, JSON; empty: everyone
  no        INTEGER NOT NULL DEFAULT 1, -- the version that holds
  by        TEXT NOT NULL DEFAULT '',
  since     TEXT NOT NULL,             -- the day it was first given
  renewed   TEXT NOT NULL,             -- the day of the version that holds
  ended     TEXT NOT NULL DEFAULT ''
);

-- The words of every version: what somebody confirmed stays as it was.
CREATE TABLE briefing_texts (
  rid       INTEGER PRIMARY KEY,
  briefing  TEXT NOT NULL REFERENCES briefings(id) ON DELETE CASCADE,
  no        INTEGER NOT NULL,
  words     TEXT NOT NULL DEFAULT '',
  file      TEXT NOT NULL DEFAULT '',
  by        TEXT NOT NULL DEFAULT '',
  at        TEXT NOT NULL,
  UNIQUE (briefing, no)
);

CREATE TABLE confirms (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  briefing  TEXT NOT NULL REFERENCES briefings(id) ON DELETE CASCADE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  no        INTEGER NOT NULL,          -- the version they read or heard
  held      TEXT NOT NULL DEFAULT '',  -- the day it was held
  held_by   TEXT NOT NULL DEFAULT '',
  at        TEXT NOT NULL DEFAULT '',  -- when they confirmed it
  paper     INTEGER NOT NULL DEFAULT 0, -- they signed on paper, so somebody else entered it
  asks      TEXT NOT NULL DEFAULT ''   -- a question they still have
);
CREATE INDEX confirms_person ON confirms(person, briefing);

-- What somebody was handed: a key, an apron, a till code.
CREATE TABLE things (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  name      TEXT NOT NULL,
  given     TEXT NOT NULL,             -- the day
  given_by  TEXT NOT NULL DEFAULT '',
  said      TEXT NOT NULL DEFAULT '',  -- when they confirmed it
  wrong     TEXT NOT NULL DEFAULT '',  -- what they say is not right
  back      TEXT NOT NULL DEFAULT '',  -- the day it came back
  back_by   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX things_person ON things(person, back);
