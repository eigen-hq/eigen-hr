-- A payslip as the payroll office made it, cut out of the paper it came in.
CREATE TABLE payslips (
  rid      INTEGER PRIMARY KEY,
  id       TEXT NOT NULL UNIQUE,
  month    TEXT NOT NULL,               -- the first of the month it is about
  run      TEXT NOT NULL,               -- the payroll it came with; an earlier month is a correction
  person   TEXT REFERENCES people(id) ON DELETE CASCADE, -- null while nobody has said whose it is
  guess    TEXT NOT NULL DEFAULT '',    -- who it might be then
  file     TEXT NOT NULL,
  pages    INTEGER NOT NULL,
  sums     TEXT NOT NULL,               -- the amounts on it in cents, a JSON list, to check it against what is known
  came     TEXT NOT NULL,
  given    TEXT NOT NULL DEFAULT '',    -- when it was handed out
  given_by TEXT NOT NULL DEFAULT '',
  opened   TEXT NOT NULL DEFAULT ''     -- when the person first read it, so the word about it goes; nobody else is told
);
CREATE INDEX payslips_person ON payslips(person, month);

-- The private links the payroll office sends payslips in by. Only the hash of a link is kept.
CREATE TABLE x_inlets (
  hash     TEXT PRIMARY KEY,
  run      TEXT NOT NULL,
  until    TEXT NOT NULL,
  files    INTEGER NOT NULL DEFAULT 0,
  bytes    INTEGER NOT NULL DEFAULT 0
);
