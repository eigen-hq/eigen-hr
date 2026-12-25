-- A talk can be at a time of day and say what it is about.
ALTER TABLE x_talks ADD COLUMN begins INTEGER NOT NULL DEFAULT 0; -- minutes from midnight, 0: no time was named
ALTER TABLE x_talks ADD COLUMN about TEXT NOT NULL DEFAULT '';

-- What one of the two thinks about for the next yearly talk while there is
-- none yet. It goes into x_thoughts once there is a day.
CREATE TABLE x_ahead (
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE, -- whose talk it is for
  by        TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  well      TEXT NOT NULL DEFAULT '',
  change    TEXT NOT NULL DEFAULT '',
  next      TEXT NOT NULL DEFAULT '',
  shared    INTEGER NOT NULL DEFAULT 0,
  at        TEXT NOT NULL,
  PRIMARY KEY (person, by)
);
