-- Who looked into somebody's file, and into what, once a day each. The person is told the day and what
-- was opened, who looks after people also sees by whom. Kept a year; no log, it is one.
CREATE TABLE x_looks (
  person TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  by     TEXT NOT NULL,             -- a person's id
  what   TEXT NOT NULL,             -- file, paper, payslip, proof, accident, copy
  day    TEXT NOT NULL,
  PRIMARY KEY (person, by, what, day)
);
