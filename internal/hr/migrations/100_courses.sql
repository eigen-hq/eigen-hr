-- What makes education leave more than days off: the course, the paper that
-- says the state recognizes it, and until when the law wants an answer. The
-- days themselves are an absence like any other.
CREATE TABLE courses (
  rid       INTEGER PRIMARY KEY,
  absence   TEXT NOT NULL UNIQUE REFERENCES absences(id) ON DELETE CASCADE,
  person    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  title     TEXT NOT NULL DEFAULT '',
  file      TEXT NOT NULL DEFAULT '',  -- the paper, empty: still missing
  asked     TEXT NOT NULL,             -- the day everything was there, the law counts from it
  answer_by TEXT NOT NULL DEFAULT '',  -- empty: the law names no day
  silence   INTEGER NOT NULL DEFAULT 0 -- no answer by then is a yes
);
CREATE INDEX courses_person ON courses(person);
