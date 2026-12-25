-- A detail of somebody's file that changes on a day to come: a new address, another lead. Until then the old one holds,
-- and on that day the daily round puts the new one in.
CREATE TABLE coming (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  field     TEXT NOT NULL,             -- as changePerson has it
  value     TEXT NOT NULL,
  day       TEXT NOT NULL,
  UNIQUE (person, field)
);
