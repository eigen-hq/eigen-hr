-- What people ask who looks after people. An answer that holds for everyone is kept once more as a
-- house rule, in general words and without who asked.
CREATE TABLE questions (
  rid      INTEGER PRIMARY KEY,
  id       TEXT NOT NULL UNIQUE,
  person   TEXT REFERENCES people(id) ON DELETE CASCADE, -- who asked; null: a house rule
  words    TEXT NOT NULL,
  asked    TEXT NOT NULL,
  answer   TEXT NOT NULL DEFAULT '',
  answered TEXT NOT NULL DEFAULT '',
  answered_by TEXT NOT NULL DEFAULT '',
  opened   TEXT NOT NULL DEFAULT ''     -- when who asked read the answer, so the word about it goes
);
CREATE INDEX questions_person ON questions(person);
