-- A clock for everyone: a page on a tablet that needs no sign-in.
CREATE TABLE clocks (
  rid       INTEGER PRIMARY KEY,
  id        TEXT NOT NULL UNIQUE,
  name      TEXT NOT NULL,
  team      TEXT NOT NULL DEFAULT '',  -- who uses it, empty: everyone
  by        TEXT NOT NULL,
  made      TEXT NOT NULL,
  closed    TEXT NOT NULL DEFAULT ''
);

-- What starts with x_ stays out of the log and its undo: these are secrets,
-- and an undo must not bring an old PIN or a closed link back.
CREATE TABLE x_clocks (
  clock     TEXT PRIMARY KEY REFERENCES clocks(id) ON DELETE CASCADE,
  token     TEXT NOT NULL UNIQUE,      -- the link, hashed
  key       BLOB NOT NULL,             -- opens what the tablet has sealed
  used      TEXT NOT NULL DEFAULT '',
  tries     INTEGER NOT NULL DEFAULT 0, -- wrong ones in this hour
  hour      TEXT NOT NULL DEFAULT ''
);
CREATE TABLE x_pins (
  person    TEXT PRIMARY KEY REFERENCES people(id) ON DELETE CASCADE,
  pin       TEXT NOT NULL DEFAULT '',  -- hashed, empty: they pick one
  code      TEXT NOT NULL DEFAULT '',  -- a one-time code to pick one with, hashed
  code_to   TEXT NOT NULL DEFAULT '',  -- its last day
  tries     INTEGER NOT NULL DEFAULT 0, -- since the last right one
  until     TEXT NOT NULL DEFAULT '',  -- no try before then
  hours     INTEGER NOT NULL DEFAULT 0 -- they want to see their balance on the clock
);
-- Each press counts once. Kept a few days, as long as one may still arrive.
CREATE TABLE x_presses (
  id        TEXT PRIMARY KEY,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  at        TEXT NOT NULL
);
