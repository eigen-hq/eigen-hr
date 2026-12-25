-- Where people work from home. No absence: nothing is counted from it. A
-- weekday holds every week, a single day goes once it is over, and a row
-- without a day stays for as long as somebody does so now and then.
CREATE TABLE homes (
  rid       INTEGER PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  day       TEXT NOT NULL,               -- a weekday from Sunday, 0 to 6, one day, 2026-12-28, or empty
  here      INTEGER NOT NULL DEFAULT 0,  -- on a single day: at work after all
  UNIQUE (person, day)
);
