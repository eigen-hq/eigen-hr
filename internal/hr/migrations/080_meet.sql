-- A date for an interview: the times somebody offers an applicant, the one
-- they picked, and what they said when none fits. One for each application;
-- the calendar knows it by its id, so new times after a date get a new one.
CREATE TABLE meets (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  applicant TEXT NOT NULL UNIQUE REFERENCES applicants(id) ON DELETE CASCADE,
  who       TEXT NOT NULL,              -- who meets them
  kind      TEXT NOT NULL,              -- here, phone, video, trial
  place     TEXT NOT NULL DEFAULT '',   -- the address, or the link of a video call
  minutes   INTEGER NOT NULL,
  times     TEXT NOT NULL DEFAULT '[]', -- when each offered one begins, UTC
  state     TEXT NOT NULL,              -- open, set, none: no time fits, off: they called it off
  at        TEXT NOT NULL DEFAULT '',   -- the one that is set
  wants     TEXT NOT NULL DEFAULT '{}', -- what would fit, or why it is off, JSON
  sent      TEXT NOT NULL,              -- when the times went out
  reminded  TEXT NOT NULL DEFAULT '',
  seq       INTEGER NOT NULL DEFAULT 0  -- how often the date was moved, as calendars count it
);
-- Nobody meets two people at once, whatever the code does.
CREATE UNIQUE INDEX meets_at ON meets(who, at) WHERE state = 'set';

-- The dates that were typed in before.
INSERT OR IGNORE INTO meets (id, applicant, who, kind, minutes, times, state, at, sent)
  SELECT 'm_' || substr(a.id, 3), a.id, j.lead, 'here', 60, json_array(a.talk_at), 'set', a.talk_at, a.moved
  FROM applicants a JOIN jobs j ON j.id = a.job
  WHERE a.stage = 'talk' AND j.lead <> '' AND a.talk_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now');
