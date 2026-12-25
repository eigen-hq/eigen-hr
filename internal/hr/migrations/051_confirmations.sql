-- A paper someone needs for others, from asking for it to having it. What it says is written from
-- the file until it is handed out, so nothing in it is old by then.
CREATE TABLE confirmations (
  rid      INTEGER PRIMARY KEY,
  id       TEXT NOT NULL UNIQUE,
  person   TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  use      TEXT NOT NULL,               -- home, bank, visa, nursery, job, other, leave, reference
  lang     TEXT NOT NULL,
  facts    TEXT NOT NULL,               -- what it says beside the name, a JSON list
  asked    TEXT NOT NULL,
  closed   TEXT NOT NULL DEFAULT '',
  closed_by TEXT NOT NULL DEFAULT '',
  answer   TEXT NOT NULL DEFAULT '',    -- why not
  paper    TEXT NOT NULL DEFAULT '',    -- what it became
  opened   TEXT NOT NULL DEFAULT ''     -- when the person first saw the answer, so the word about it goes
);
CREATE INDEX confirmations_person ON confirmations(person);
