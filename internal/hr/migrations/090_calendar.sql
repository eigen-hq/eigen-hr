-- Leads who want the days off of their team in their own calendar. x_ keeps it
-- out of the log and its undo: it is nobody else's business.
CREATE TABLE x_teamdays (
  person    TEXT PRIMARY KEY REFERENCES people(id) ON DELETE CASCADE
);
