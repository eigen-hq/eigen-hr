-- Someone's own calendar on their phone, behind a private address. x_ keeps it
-- out of the log and its undo: an address that is off must stay off.
CREATE TABLE x_feeds (
  person    TEXT PRIMARY KEY REFERENCES people(id) ON DELETE CASCADE,
  token     TEXT NOT NULL UNIQUE,        -- the address, hashed
  made      TEXT NOT NULL,
  used      TEXT NOT NULL DEFAULT '',    -- when a calendar last came for it
  team      INTEGER NOT NULL DEFAULT 0,  -- a lead wants to see who has a day off too
  tag       TEXT NOT NULL DEFAULT '',    -- what it said last, hashed
  changed   TEXT NOT NULL DEFAULT ''     -- since when it says that
);
