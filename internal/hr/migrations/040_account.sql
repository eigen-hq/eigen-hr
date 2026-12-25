-- Hours put right on someone's time account, with the sentence they read.
CREATE TABLE corrections (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  day       TEXT NOT NULL,             -- the day it is about
  minutes   INTEGER NOT NULL,          -- below zero: taken off
  why       TEXT NOT NULL,
  by        TEXT NOT NULL,             -- a person's id
  at        TEXT NOT NULL
);
CREATE INDEX corrections_person ON corrections(person, day);

-- A day someone else entered or changed: how the person had it, and when they
-- saw it. What others entered before this was there counts as seen.
ALTER TABLE days ADD COLUMN was TEXT NOT NULL DEFAULT '';
ALTER TABLE days ADD COLUMN seen TEXT NOT NULL DEFAULT '';
UPDATE days SET seen = confirmed WHERE confirmed_by <> '';

-- Something on the start page someone puts off for a while.
CREATE TABLE later (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  wait      TEXT NOT NULL,             -- what waits, by its id
  until     TEXT NOT NULL,
  UNIQUE (person, wait)
);

-- Whose account went far, as the round of the day found it: a start page then
-- looks at these alone.
CREATE TABLE x_far (person TEXT PRIMARY KEY REFERENCES people(id) ON DELETE CASCADE);
